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

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
)

var (
	_ = BeforeSuite(func() { Expect(testutil.SetUpGlobalDatabase()).To(Succeed()) })
	_ = AfterSuite(func() { Expect(testutil.TeardownGlobalDatabase()).To(Succeed()) })
)

var _ = Describe("CheckBuildSource", func() {
	var (
		ctx     context.Context
		db      *mongo.Database
		appID   string
		router  *gin.Engine
		checked []string
		allowed bool
	)

	BeforeEach(func() {
		db = testutil.NewDB(GinkgoT())
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester"))
		appID = "check-" + bson.NewObjectID().Hex()
		allowed = true
		checked = nil
		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		build.Register(router.Group(""), &Handler{registry: &storereg.Registry{DB: db}})
		DeferCleanup(mockey.UnPatchAll)
		mockey.Mock(perm.ValidateAppByID).To(func(
			_ context.Context, _ *storereg.Registry, id string, typ perm.Type,
		) (*bkmsapp.Application, error) {
			Expect(id).To(Equal(appID))
			Expect(typ).To(Equal(perm.TypeEdit))
			if !allowed {
				return nil, bkerrs.New(bkerrs.ErrCodeNotFound, "app not found")
			}
			return &bkmsapp.Application{ID: id, WorkspaceID: "ws", Type: bkmsapp.AppTypeBKMSApp}, nil
		}).Build()
		mockey.Mock(coderepo.CheckBranches).To(func(
			_ context.Context, _ *mongo.Database, spec coderepo.SaveSpec, branches []string,
		) (map[string]bool, error) {
			Expect(spec.WorkspaceID).To(Equal("ws"))
			Expect(spec.Alias).To(Equal("group/new"))
			checked = append([]string{}, branches...)
			return map[string]bool{"main": true}, nil
		}).Build()
		DeferCleanup(func() { Expect(imagebuild.DeleteAppBuildConfigs(ctx, db, appID)).To(Succeed()) })
	})

	check := func(status int) serializer.CheckBuildSourceOutput {
		body := `{"codeRepo":{"type":"TGit","repoAlias":"group/new","repoURL":"https://git.example.com/group/new.git"}}`
		req := httptest.NewRequest(http.MethodPost, "/apps/"+appID+"/build-source/check", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req.WithContext(ctx))
		Expect(rec.Code).To(Equal(status), rec.Body.String())
		var out serializer.CheckBuildSourceOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		return out
	}

	It("checks only live configurations without changing the source or defaults", func() {
		cfg := &imagebuild.AppBuildConfig{
			AppID: appID, SourceType: imagebuild.SourceTypeCodeRepository,
			CodeRepo: &imagebuild.CodeRepoConfig{
				CodeRepo:            imagebuild.CodeRepo{RepoAlias: "group/old"},
				CodeRepoBuildConfig: imagebuild.CodeRepoBuildConfig{DefaultBranch: "main"},
			},
		}
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, cfg, "tester")).To(Succeed())
		for _, name := range []string{"release", "deleted"} {
			write := cfg.ToBuildConfigWrite()
			write.ConfigName = name
			write.CodeRepo.DefaultBranch = name
			added, err := imagebuild.CreateBuildConfig(ctx, db, write, "tester")
			Expect(err).NotTo(HaveOccurred())
			if name == "deleted" {
				Expect(imagebuild.DeleteBuildConfig(ctx, db, appID, added.ConfigID, "tester")).To(Succeed())
			}
		}
		before, err := imagebuild.ListAppBuildConfigs(ctx, db, appID)
		Expect(err).NotTo(HaveOccurred())
		out := check(http.StatusOK)
		Expect(checked).To(Equal([]string{"main", "release"}))
		Expect(out.Data.Configs).To(HaveLen(2))
		Expect(out.Data.Configs[0].ConfigID).To(Equal(cfg.ConfigID.Hex()))
		Expect(out.Data.Configs[0].BranchExists).To(BeTrue())
		Expect(out.Data.Configs[1].ConfigName).To(Equal("release"))
		Expect(out.Data.Configs[1].BranchExists).To(BeFalse())
		Expect(imagebuild.ListAppBuildConfigs(ctx, db, appID)).To(Equal(before))
	})

	It("prepares the target for pipeline applications with no previous branches", func() {
		cfg := &imagebuild.AppBuildConfig{
			AppID: appID, SourceType: imagebuild.SourceTypePipeline,
			Pipeline: &imagebuild.PipelineConfig{PipelineID: "pipeline"},
		}
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, cfg, "tester")).To(Succeed())
		out := check(http.StatusOK)
		Expect(checked).To(Equal([]string{}))
		Expect(out.Data.Configs).NotTo(BeNil())
		Expect(out.Data.Configs).To(BeEmpty())
	})

	It("stops before registration if app validation fails", func() {
		allowed = false
		check(http.StatusNotFound)
		Expect(checked).To(BeNil())
	})
})
