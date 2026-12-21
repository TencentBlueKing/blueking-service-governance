/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

package bkci

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	bkcierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/errs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	cloudbkci "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/tof"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const (
	managerTestWorkspaceID = "test-workspace"
	managerTestProjectCode = "test-project"
)

// mockUser creates a mock user for testing
func mockUser() auth.User {
	return auth.NewUserByID("test-user", auth.UserCredential{AccessToken: "test-token"})
}

// mockProject creates a mock bkci project
func mockProject() *Project {
	return &Project{
		ID:          "test-project-id",
		Code:        managerTestProjectCode,
		WorkspaceID: managerTestWorkspaceID,
		Creator:     "test-user",
	}
}

func setupManagerTestStores() (*ProjectStore, *PipelineStore, *PipelineTemplateStore) {
	Expect(testutil.CleanupMetaColl(ProjectMeta)).To(Succeed())
	Expect(testutil.CleanupMetaColl(PipelineMeta)).To(Succeed())
	Expect(testutil.CleanupMetaColl(PipelineTemplateMeta)).To(Succeed())
	Expect(testutil.CleanupMetaColl(BuildNodeBindingMeta)).To(Succeed())

	return testutil.NewStore(GinkgoT(), ProjectMeta),
		testutil.NewStore(GinkgoT(), PipelineMeta),
		testutil.NewStore(GinkgoT(), PipelineTemplateMeta)
}

func makeVMBuildStages(publicBuildType, script string) []map[string]any {
	return []map[string]any{{
		"id": "stage-build",
		"containers": []any{map[string]any{
			"@type":        "vmBuild",
			"classType":    "vmBuild",
			"dispatchType": map[string]any{"buildType": publicBuildType, "imageCode": "bkci"},
			"elements":     []any{map[string]any{"@type": "linuxScript", "script": script}},
		}},
	}}
}

func extractVMBuildDispatch(stages []map[string]any) map[string]any {
	GinkgoHelper()
	for _, stage := range stages {
		containers, ok := stage["containers"].([]any)
		if !ok {
			continue
		}
		for _, item := range containers {
			container, ok := item.(map[string]any)
			if ok && isVMBuildContainer(container) {
				dispatch, ok := container["dispatchType"].(map[string]any)
				Expect(ok).To(BeTrue())
				return dispatch
			}
		}
	}
	Fail("vmBuild dispatchType not found in stages")
	return nil
}

func createManagerTestTemplate(
	ctx context.Context, tmplStore *PipelineTemplateStore, pipelineType PipelineType, version, publicBuildType string,
) *PipelineTemplate {
	tmpl := &PipelineTemplate{
		ID:          "0348a1df-44de-29b2-1c94-2d42841c009d-" + string(pipelineType),
		Type:        string(pipelineType),
		Version:     version,
		Name:        "updated pipeline",
		Description: "updated description",
		Stages:      makeVMBuildStages(publicBuildType, "step-"+version),
	}
	_, err := tmplStore.Upsert(ctx, tmpl, ByType(tmpl.Type))
	Expect(err).NotTo(HaveOccurred())
	return tmpl
}

var _ = Describe("NewProjectManager", func() {
	It("should create valid ProjectManager instance", func() {
		workspaceID := "test-workspace"
		manager := NewProjectManager(testutil.NewDB(GinkgoT()), workspaceID)
		Expect(manager).NotTo(BeNil())
		Expect(manager.workspaceID).To(Equal(workspaceID))
	})
})

var _ = Describe("DefaultProjectCode", func() {
	It("should return code in format 'bkms-{workspaceID}'", func() {
		Expect(DefaultProjectCode("test-workspace")).To(Equal("bkms-test-workspace"))
	})
})

var _ = Describe("ProjectManager Initialize", func() {
	var (
		ctx          context.Context
		manager      *ProjectManager
		projectStore *ProjectStore
		// 多租户模式（测试可通过环境变量开启）下入库的是带租户前缀的蓝盾项目 Code
		expectedCode string
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		manager = NewProjectManager(testutil.NewDB(GinkgoT()), managerTestWorkspaceID)
		projectStore, _, _ = setupManagerTestStores()
		expectedCode = addBKCIProjectTenantPrefix(ctx, managerTestProjectCode)
	})

	Context("Success Scenarios", func() {
		It("should return existing project when workspace already has it", func() {
			existingProj := mockProject()
			existingProj.Code = expectedCode
			Expect(projectStore.Create(ctx, existingProj)).To(Succeed())

			proj, err := manager.Initialize(ctx, managerTestProjectCode, "test-obs-id", "test-obs-name")

			Expect(err).NotTo(HaveOccurred())
			Expect(proj.Code).To(Equal(expectedCode))
		})

		It("should create new project successfully", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				mockey.Mock(auth.MustGetUser).Return(mockUser()).Build()
				mockey.Mock(tof.GetUserOrganization).Return(&tof.Organization{
					BgID:      "1",
					BgName:    "Test BG",
					DeptID:    "100",
					DeptName:  "Test Dept",
					GroupID:   "10",
					GroupName: "Test Group",
				}, nil).Build()

				proj, err := manager.Initialize(ctx, managerTestProjectCode, "test-obs-id", "test-obs-name")

				Expect(err).NotTo(HaveOccurred())
				Expect(proj.Code).To(Equal(expectedCode))
				Expect(proj.WorkspaceID).To(Equal(managerTestWorkspaceID))

				stored, err := projectStore.Get(ctx, ByWorkspace(managerTestWorkspaceID))
				Expect(err).NotTo(HaveOccurred())
				Expect(stored.Code).To(Equal(expectedCode))
			})
		})

		It("should use default project code when not specified", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				mockey.Mock(auth.MustGetUser).Return(mockUser()).Build()
				mockey.Mock(tof.GetUserOrganization).Return(&tof.Organization{}, nil).Build()

				proj, err := manager.Initialize(ctx, "", "test-obs-id", "test-obs-name")

				Expect(err).NotTo(HaveOccurred())
				Expect(proj.Code).To(Equal(addBKCIProjectTenantPrefix(ctx, "bkms-test-workspace")))
			})
		})

		// stub 客户端的 GetProject 总是成功，Initialize 走不到创建分支，因此直接测 createBKCIProject
		It("should create bkci project with empty organization when tof is not registered", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				mockey.Mock(auth.MustGetUser).Return(mockUser()).Build()
				var createdOrg *tof.Organization
				mockey.Mock((*cloudbkci.StubApiClient).CreateProject).To(
					func(_ *cloudbkci.StubApiClient, _ context.Context, _, _, _ string, org *tof.Organization) error {
						createdOrg = org
						return nil
					},
				).Build()

				proj, err := manager.createBKCIProject(ctx, expectedCode, "", "")

				Expect(err).NotTo(HaveOccurred())
				Expect(proj.Code).To(Equal(expectedCode))
				Expect(createdOrg).To(BeNil())
			})
		})
	})

	Context("Error Scenarios", func() {
		It("should fail creating bkci project when querying user organization fails", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				mockey.Mock(auth.MustGetUser).Return(mockUser()).Build()
				mockey.Mock(tof.GetUserOrganization).Return(nil, errors.New("tof api not found")).Build()

				proj, err := manager.createBKCIProject(ctx, expectedCode, "", "")

				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("organization"))
				Expect(proj).To(BeNil())
			})
		})

		It("should fail when workspace has different project", func() {
			existingProj := mockProject()
			existingProj.Code = "another-project"
			Expect(projectStore.Create(ctx, existingProj)).To(Succeed())

			proj, err := manager.Initialize(ctx, managerTestProjectCode, "test-obs-id", "test-obs-name")

			Expect(err).To(MatchError(ErrWorkspaceAlreadyHasProject))
			Expect(err.Error()).To(ContainSubstring("already has project"))
			Expect(proj).To(BeNil())
		})

		It("should fail when project code used by another workspace", func() {
			existingProj := mockProject()
			existingProj.Code = expectedCode
			existingProj.WorkspaceID = "another-workspace"
			Expect(projectStore.Create(ctx, existingProj)).To(Succeed())

			proj, err := manager.Initialize(ctx, managerTestProjectCode, "test-obs-id", "test-obs-name")

			Expect(err).To(HaveOccurred())
			Expect(errors.Is(err, ErrProjectCodeAlreadyUsed)).To(BeTrue())
			Expect(proj).To(BeNil())
		})

		// 测的是：蓝盾项目 Code 全局唯一，其他租户已绑定的项目也算占用，在写库前就以
		// ErrProjectCodeAlreadyUsed 拒绝（而不是撞唯一索引），且报错里不暴露对方的工作空间
		It("should fail when project code used by a workspace of another tenant", func() {
			existingProj := mockProject()
			existingProj.Code = expectedCode
			existingProj.WorkspaceID = "another-tenant-workspace"
			Expect(projectStore.Create(ctx, existingProj, store.TenantOf("another-tenant"))).To(Succeed())

			proj, err := manager.Initialize(ctx, managerTestProjectCode, "test-obs-id", "test-obs-name")

			Expect(errors.Is(err, ErrProjectCodeAlreadyUsed)).To(BeTrue())
			Expect(err.Error()).NotTo(ContainSubstring("another-tenant-workspace"))
			Expect(proj).To(BeNil())
		})
	})
})

var _ = Describe("bkci project code tenant prefix", func() {
	var ctx context.Context

	setMultiTenantMode := func(enabled bool) {
		origin := config.G.Tenant.EnableMultiTenantMode
		config.G.Tenant.EnableMultiTenantMode = enabled
		DeferCleanup(func() { config.G.Tenant.EnableMultiTenantMode = origin })
	}

	BeforeEach(func() {
		ctx = tenant.WithTenantID(context.Background(), "system")
	})

	It("adds tenant prefix in multi-tenant mode", func() {
		setMultiTenantMode(true)
		Expect(addBKCIProjectTenantPrefix(ctx, "bkms-nicole-1")).To(Equal("system.bkms-nicole-1"))
		Expect(trimBKCIProjectTenantPrefix(ctx, "system.bkms-nicole-1")).To(Equal("bkms-nicole-1"))
	})

	It("keeps code that already has tenant prefix", func() {
		setMultiTenantMode(true)
		Expect(addBKCIProjectTenantPrefix(ctx, "system.bkms-nicole-1")).To(Equal("system.bkms-nicole-1"))
	})

	It("keeps code unchanged in single-tenant mode", func() {
		setMultiTenantMode(false)
		Expect(addBKCIProjectTenantPrefix(ctx, "bkms-nicole-1")).To(Equal("bkms-nicole-1"))
		Expect(trimBKCIProjectTenantPrefix(ctx, "bkms-nicole-1")).To(Equal("bkms-nicole-1"))
	})

	It("creates bkci project with code without tenant prefix", func() {
		setMultiTenantMode(true)
		mockey.PatchConvey("test", GinkgoT(), func() {
			mockey.Mock(auth.MustGetUser).Return(mockUser()).Build()
			var createdName string
			mockey.Mock((*cloudbkci.StubApiClient).CreateProject).To(
				func(_ *cloudbkci.StubApiClient, _ context.Context, code, _, _ string, _ *tof.Organization) error {
					createdName = code
					return nil
				},
			).Build()
			manager := NewProjectManager(testutil.NewDB(GinkgoT()), managerTestWorkspaceID)

			proj, err := manager.createBKCIProject(ctx, "system.bkms-nicole-1", "", "")

			Expect(err).NotTo(HaveOccurred())
			Expect(createdName).To(Equal("bkms-nicole-1"))
			Expect(proj.Code).To(Equal("system.bkms-nicole-1"))
		})
	})
})

var _ = Describe("shouldUpdateBuiltinPipelineFromTemplate", func() {
	DescribeTable("should decide whether to update by semver versions",
		func(currentVersion, templateVersion string, expected, expectErr bool) {
			actual, err := shouldUpdateBuiltinPipelineFromTemplate(currentVersion, templateVersion)

			Expect(actual).To(Equal(expected))
			Expect(err != nil).To(Equal(expectErr))
		},
		Entry("current version is lower than template version", "1.0.0", "1.1.0", true, false),
		Entry("current version equals template version", "1.1.0", "1.1.0", false, false),
		Entry("current version is greater than template version", "1.2.0", "1.1.0", false, false),
		Entry("current version is invalid", "not-a-semver", "1.0.0", true, false),
		Entry("current version is empty", "", "1.0.0", true, false),
		Entry("template version is invalid", "1.0.0", "not-a-semver", false, true),
	)
})

var _ = Describe("PipelineManager Initialize", func() {
	var (
		ctx           context.Context
		manager       *PipelineManager
		projectStore  *ProjectStore
		pipelineStore *PipelineStore
		templateStore *PipelineTemplateStore
		bindingStore  *BuildNodeBindingStore
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		manager = NewPipelineManager(testutil.NewDB(GinkgoT()), managerTestWorkspaceID)
		projectStore, pipelineStore, templateStore = setupManagerTestStores()
		bindingStore = testutil.NewStore(GinkgoT(), BuildNodeBindingMeta)
	})

	seedBinding := func(agentHashID string) {
		GinkgoHelper()
		Expect(bindingStore.Create(ctx, &BuildNodeBinding{
			WorkspaceID: managerTestWorkspaceID,
			ProjectCode: managerTestProjectCode,
			NodeHashID:  "node-" + agentHashID,
			AgentHashID: agentHashID,
			DisplayName: "agent-" + agentHashID,
			IP:          "127.0.0.10",
			OSName:      "linux",
			Updater:     "test-user",
		})).To(Succeed())
	}

	It("should return custom pipeline directly without template version or build node check", func() {
		seedBinding("agent-a")
		pipeline := &Pipeline{
			ID:          "p-custom-pipeline-id",
			Type:        "p-custom-pipeline-id",
			WorkspaceID: managerTestWorkspaceID,
			ProjectCode: managerTestProjectCode,
			Creator:     "test-user",
		}
		Expect(pipelineStore.Create(ctx, pipeline)).To(Succeed())

		result, err := manager.Initialize(ctx, pipeline.Type)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.ID).To(Equal(pipeline.ID))
		Expect(result.Type).To(Equal(pipeline.Type))
		Expect(result.AppliedBuildAgentHashID).To(BeEmpty())
	})

	It("creates and updates builtin pipelines according to template version and build node binding", func() {
		Expect(projectStore.Create(ctx, mockProject())).To(Succeed())
		createManagerTestTemplate(ctx, templateStore, PipelineTypeHelmGitBuild, "1.0.0", "PUBLIC_BUILD")
		createManagerTestTemplate(ctx, templateStore, PipelineTypeDockerfile, "1.0.0", "PUBLIC_BUILD")

		mockey.PatchConvey("builtin lifecycle", GinkgoT(), func() {
			user := mockUser()
			mockey.Mock(auth.MustGetUser).Return(user).Build()
			mockey.Mock(cloudbkci.New).Return(cloudbkci.NewStub(user), nil).Build()

			var (
				seq            int
				updateCalls    int
				updateErr      error
				capturedStages []map[string]any
			)
			mockey.Mock((*cloudbkci.StubApiClient).CreatePipeline).To(
				func(_ *cloudbkci.StubApiClient, _ context.Context, proj, _, _ string, stages []map[string]any) (string, error) {
					seq++
					capturedStages = stages
					return fmt.Sprintf("p-created-%s-%d", proj, seq), nil
				},
			).
				Build()
			mockey.Mock((*cloudbkci.StubApiClient).UpdatePipeline).To(
				func(_ *cloudbkci.StubApiClient, _ context.Context, _, _, _, _ string, stages []map[string]any) error {
					updateCalls++
					capturedStages = stages
					return updateErr
				},
			).Build()

			// 1. 未绑定时新建保留模板自带的默认调度段
			helmPipe, err := manager.Initialize(ctx, string(PipelineTypeHelmGitBuild))
			Expect(err).NotTo(HaveOccurred())
			Expect(helmPipe.AppliedBuildAgentHashID).To(BeEmpty())
			Expect(extractVMBuildDispatch(capturedStages)).To(HaveKeyWithValue("buildType", "PUBLIC_BUILD"))

			// 2. 绑定后新建写入 THIRD_PARTY_AGENT_ID；版本与绑定均未变时再次 Initialize 不调蓝盾
			seedBinding("xmnvakgm")
			dockerPipe, err := manager.Initialize(ctx, string(PipelineTypeDockerfile))
			Expect(err).NotTo(HaveOccurred())
			Expect(dockerPipe.AppliedBuildAgentHashID).To(Equal("xmnvakgm"))
			Expect(extractVMBuildDispatch(capturedStages)).To(Equal(map[string]any{
				"buildType": "THIRD_PARTY_AGENT_ID",
				"agentType": "ID",
				"isEnv":     false,
				"isSingle":  true,
				"value":     "xmnvakgm",
			}))
			_, err = manager.Initialize(ctx, string(PipelineTypeDockerfile))
			Expect(err).NotTo(HaveOccurred())
			Expect(updateCalls).To(Equal(0))

			// 3. 模板版本升高时采用新模板步骤，同时保留已绑定的构建机
			createManagerTestTemplate(ctx, templateStore, PipelineTypeDockerfile, "1.1.0", "PUBLIC_BUILD")
			res, err := manager.Initialize(ctx, string(PipelineTypeDockerfile))
			Expect(err).NotTo(HaveOccurred())
			Expect(updateCalls).To(Equal(1))
			Expect(res.TemplateVersion).To(Equal("1.1.0"))
			Expect(res.AppliedBuildAgentHashID).To(Equal("xmnvakgm"))
			Expect(extractVMBuildDispatch(capturedStages)).To(HaveKeyWithValue("value", "xmnvakgm"))

			// 4. 解除绑定后回退为模板默认的 PUBLIC_BUILD，并清空本地已应用构建机
			_, err = bindingStore.DeleteMany(ctx, ByWorkspace(managerTestWorkspaceID))
			Expect(err).NotTo(HaveOccurred())
			res, err = manager.Initialize(ctx, string(PipelineTypeDockerfile))
			Expect(err).NotTo(HaveOccurred())
			Expect(updateCalls).To(Equal(2))
			Expect(res.AppliedBuildAgentHashID).To(BeEmpty())
			Expect(extractVMBuildDispatch(capturedStages)).To(HaveKeyWithValue("buildType", "PUBLIC_BUILD"))

			// 5. 蓝盾更新失败时本地模板版本和已应用构建机都不前进
			seedBinding("agent-next")
			createManagerTestTemplate(ctx, templateStore, PipelineTypeDockerfile, "1.2.0", "PUBLIC_BUILD")
			updateErr = errors.New("bkci 500")
			_, err = manager.Initialize(ctx, string(PipelineTypeDockerfile))
			Expect(err).To(MatchError(ContainSubstring("bkci 500")))

			stored, err := pipelineStore.Get(
				ctx, ByWorkspaceAndType(managerTestWorkspaceID, string(PipelineTypeDockerfile)),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.TemplateVersion).To(Equal("1.1.0"))
			Expect(stored.AppliedBuildAgentHashID).To(BeEmpty())
		})
	})

	It("enrolls the base registry on creation or first upgrade and retries after permission errors", func() {
		const host = "base.example.com"
		prevConfig := config.G
		config.G = &config.Config{}
		config.G.ImageBuild.BaseImageRegistry = config.BaseImageRegistryConfig{
			Host: host, Username: "reader", Password: "fixture-only",
		}
		DeferCleanup(func() { config.G = prevConfig })
		Expect(projectStore.Create(ctx, mockProject())).To(Succeed())
		tmpl := createManagerTestTemplate(ctx, templateStore, PipelineTypeDockerfile, "1.7.0", "DOCKER")
		setHost := func(value string) {
			GinkgoHelper()
			tmpl.BaseImageRegistryHost = value
			_, err := templateStore.Upsert(ctx, tmpl, ByType(tmpl.Type))
			Expect(err).NotTo(HaveOccurred())
		}

		mockey.PatchConvey("base registry lifecycle", GinkgoT(), func() {
			user := mockUser()
			mockey.Mock(auth.MustGetUser).Return(user).Build()
			mockey.Mock(cloudbkci.New).Return(cloudbkci.NewStub(user), nil).Build()
			var createErr error
			creates := mockey.Mock((*cloudbkci.StubApiClient).CreateCredential).To(
				func(_ *cloudbkci.StubApiClient, _ context.Context, project, id, desc, username, password string) error {
					Expect(project).To(Equal(managerTestProjectCode))
					Expect(id).To(Equal(BuildBaseImageCredentialID(host)))
					Expect(desc).To(Equal("bkms base image credential (read-only) for registry " + host))
					Expect(username).To(Equal("reader"))
					Expect(password).To(Equal("fixture-only"))
					return createErr
				},
			).
				Build()

			// 新空间直接登记；重复构建无需普通开发者拥有凭证管理权限
			setHost(host)
			p, err := manager.Initialize(ctx, tmpl.Type)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.AppliedBaseImageRegistryHost).To(Equal(host))
			_, err = manager.Initialize(ctx, tmpl.Type)
			Expect(err).NotTo(HaveOccurred())
			Expect(creates.Times()).To(Equal(1))

			// 无版本变化也要移除旧引用；重新启用时模拟存量空间首次补齐失败
			setHost("")
			p, err = manager.Initialize(ctx, tmpl.Type)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.AppliedBaseImageRegistryHost).To(BeEmpty())
			setHost(host)
			createErr = &cloudbkci.APIError{HTTPStatus: http.StatusForbidden}
			_, err = manager.Initialize(ctx, tmpl.Type)
			Expect(err).To(MatchError(bkcierrs.ErrBaseImageCredentialDenied))

			// 管理员补齐后重试只引用已有凭证，不覆盖账号
			mockey.Mock((*cloudbkci.StubApiClient).CredentialExists).Return(true, nil).Build()
			p, err = manager.Initialize(ctx, tmpl.Type)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.AppliedBaseImageRegistryHost).To(Equal(host))
			Expect(creates.Times()).To(Equal(2))
		})
	})

	It("SyncBuildAgent overwrites mismatched builtin pipelines and skips custom and 404", func() {
		prevConfig := config.G
		config.G = &config.Config{
			HTTPServer: config.HTTPServerConfig{PublicBaseURL: "https://bkms.example.com"},
		}
		DeferCleanup(func() { config.G = prevConfig })

		createManagerTestTemplate(ctx, templateStore, PipelineTypeDockerfile, "1.0.0", "DOCKER")
		createManagerTestTemplate(ctx, templateStore, PipelineTypeHelmGitBuild, "1.0.0", "PUBLIC_BUILD")
		_, err := templateStore.Upsert(ctx, &PipelineTemplate{
			ID:      "0348a1df-44de-29b2-1c94-2d42841c009d-build-trigger",
			Type:    string(PipelineTypeBuildTrigger),
			Version: "1.0.0",
			Name:    "[bkms] 自动构建触发（[[ .appID ]]）",
			Stages:  makeVMBuildStages("DOCKER", "curl [[ .callbackURL ]] token=[[ .credentialID ]]"),
		}, ByType(string(PipelineTypeBuildTrigger)))
		Expect(err).NotTo(HaveOccurred())

		for _, p := range []*Pipeline{
			{
				ID: "p-docker", Type: string(PipelineTypeDockerfile),
				WorkspaceID: managerTestWorkspaceID, ProjectCode: managerTestProjectCode, TemplateVersion: "1.0.0",
			},
			{
				ID: "p-helm", Type: string(PipelineTypeHelmGitBuild),
				WorkspaceID: managerTestWorkspaceID, ProjectCode: managerTestProjectCode, TemplateVersion: "1.0.0",
			},
			{
				ID: "p-bt", Type: string(BuildTriggerPipelineType("demo-app")),
				WorkspaceID: managerTestWorkspaceID, ProjectCode: managerTestProjectCode, TemplateVersion: "1.0.0",
			},
			{
				ID: "p-bt-deleted", Type: string(BuildTriggerPipelineType("deleted-app")),
				WorkspaceID: managerTestWorkspaceID, ProjectCode: managerTestProjectCode, TemplateVersion: "1.0.0",
			},
			{
				ID: "p-custom", Type: "p-custom",
				WorkspaceID: managerTestWorkspaceID, ProjectCode: managerTestProjectCode,
			},
		} {
			Expect(pipelineStore.Create(ctx, p)).To(Succeed())
		}

		mockey.PatchConvey("sync build agent", GinkgoT(), func() {
			user := mockUser()
			mockey.Mock(auth.MustGetUser).Return(user).Build()
			mockey.Mock(cloudbkci.New).Return(cloudbkci.NewStub(user), nil).Build()

			failDockerOnce := true
			updatedByID := map[string]map[string]any{}
			var capturedBTName string

			mockey.Mock((*cloudbkci.StubApiClient).UpdatePipeline).To(
				func(
					_ *cloudbkci.StubApiClient, _ context.Context, _, pipelineID, name, _ string, stages []map[string]any,
				) error {
					if pipelineID == "p-bt-deleted" {
						return cloudbkci.ObjectNotFound
					}
					if pipelineID == "p-docker" && failDockerOnce {
						failDockerOnce = false
						return errors.New("bkci timeout")
					}
					if pipelineID == "p-bt" {
						capturedBTName = name
					}
					updatedByID[pipelineID] = extractVMBuildDispatch(stages)
					return nil
				},
			).Build()

			seedBinding("stub-agent-1")

			// 单条失败不阻塞其余流水线，远端 404 跳过，自定义流水线不动
			Expect(manager.SyncBuildAgent(ctx)).To(MatchError(ContainSubstring("bkci timeout")))
			Expect(updatedByID).To(HaveKey("p-helm"))
			Expect(updatedByID).To(HaveKey("p-bt"))
			Expect(updatedByID).NotTo(HaveKey("p-bt-deleted"))
			Expect(updatedByID).NotTo(HaveKey("p-custom"))
			Expect(capturedBTName).To(Equal("[bkms] 自动构建触发（demo-app）"))

			// 重试仅补齐失败项；构建机一致时不因模板升版误触发更新
			createManagerTestTemplate(ctx, templateStore, PipelineTypeHelmGitBuild, "2.0.0", "PUBLIC_BUILD")
			updatedByID = map[string]map[string]any{}
			Expect(manager.SyncBuildAgent(ctx)).To(Succeed())
			Expect(updatedByID).To(HaveLen(1))
			Expect(updatedByID["p-docker"]).To(HaveKeyWithValue("value", "stub-agent-1"))

			// 解绑后回退各自模板默认调度段
			_, err := bindingStore.DeleteMany(ctx, ByWorkspace(managerTestWorkspaceID))
			Expect(err).NotTo(HaveOccurred())
			updatedByID = map[string]map[string]any{}
			Expect(manager.SyncBuildAgent(ctx)).To(Succeed())
			Expect(updatedByID["p-docker"]).To(HaveKeyWithValue("buildType", "DOCKER"))
			Expect(updatedByID["p-helm"]).To(HaveKeyWithValue("buildType", "PUBLIC_BUILD"))
			Expect(updatedByID["p-bt"]).To(HaveKeyWithValue("buildType", "DOCKER"))
		})
	})
})
