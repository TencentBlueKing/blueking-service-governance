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

package appmodel

import (
	"context"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/gpa"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

var _ = Describe("resolveReplicas", func() {
	var (
		ctx      context.Context
		db       *mongo.Database
		env      *bkmsenv.Environment
		deployer *Deployer
		appID    string
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		appID = "app-" + stringx.Random(6)
		env = &bkmsenv.Environment{Name: "prod"}
		deployer = &Deployer{db: db, app: &bkmsapp.Application{ID: appID}}
		configs := store.Of(db, gpa.ConfigMeta)
		DeferCleanup(func() { _, _ = configs.DeleteMany(ctx, gpa.ByApp(appID)) })
	})

	// createGPAConfig 为应用在 env 环境创建副本数范围为 [2, 10] 的 GPA 配置
	createGPAConfig := func(enabled bool) {
		configs := store.Of(db, gpa.ConfigMeta)
		Expect(gpa.CreateConfig(ctx, configs, &gpa.GPAConfig{
			AppID:       appID,
			EnvName:     env.Name,
			MinReplicas: 2,
			MaxReplicas: 10,
			Metrics:     []gpa.GPAMetric{{Resource: gpa.ResourceCPU, AverageUtilization: 60}},
		})).To(Succeed())
		if !enabled {
			Expect(gpa.UpdateConfig(ctx, configs, appID, env.Name, &gpa.ConfigUpdateData{
				Enabled: lo.ToPtr(false),
			})).To(Succeed())
		}
	}

	// createSpec 为应用创建默认副本数为 defaultReplicas 的规格，envReplicas 不为 nil 时为 env 环境覆盖副本数
	createSpec := func(defaultReplicas int32, envReplicas *int32) {
		Expect(appmodel.CreateAppModel(ctx, db, &appmodel.AppModel{
			AppID: appID,
			Workload: appmodel.Workload{
				Resources: map[string]string{"cpu": "100m-200m", "memory": "256Mi-512Mi"},
			},
		})).To(Succeed())
		Expect(appspec.SetDefault(ctx, db, appID, &appspec.AppSpec{
			Resources: &appspec.ResourcesSpec{
				Replicas:       lo.ToPtr(defaultReplicas),
				CPURequests:    lo.ToPtr("100m"),
				CPULimits:      lo.ToPtr("200m"),
				MemoryRequests: lo.ToPtr("256Mi"),
				MemoryLimits:   lo.ToPtr("512Mi"),
			},
		})).To(Succeed())
		if envReplicas != nil {
			Expect(appspec.SetReplicas(ctx, db, appID, env.Name, *envReplicas)).To(Succeed())
		}
	}

	// mockLiveReplicas 模拟集群中主工作负载的副本数，live 为 nil 表示工作负载不存在
	mockLiveReplicas := func(live *int32) {
		mockey.Mock((*Deployer).getLiveReplicas).Return(live, nil).Build()
	}

	Context("when replicas is specified", func() {
		It("keeps the requested replicas without querying the cluster when gpa is not configured", func() {
			mockey.PatchConvey("cluster should not be queried", GinkgoT(), func() {
				getLive := mockey.Mock((*Deployer).getLiveReplicas).Return(lo.ToPtr(int32(8)), nil).Build()

				got, err := deployer.resolveReplicas(ctx, env, "", lo.ToPtr(int32(3)))
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal(int32(3)))
				Expect(getLive.Times()).To(BeZero())
			})
		})

		It("keeps the requested replicas when gpa is disabled", func() {
			createGPAConfig(false)
			got, err := deployer.resolveReplicas(ctx, env, "", lo.ToPtr(int32(3)))
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(int32(3)))
		})

		It("keeps the requested replicas for traffic lane deployments even if gpa is enabled", func() {
			createGPAConfig(true)
			got, err := deployer.resolveReplicas(ctx, env, "lane-a", lo.ToPtr(int32(1)))
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(int32(1)))
		})

		It("uses the live replicas when gpa is enabled and the workload exists", func() {
			createGPAConfig(true)
			mockey.PatchConvey("workload scaled out by gpa", GinkgoT(), func() {
				mockLiveReplicas(lo.ToPtr(int32(8)))

				// 请求的副本数小于集群中的副本数时不缩容
				got, err := deployer.resolveReplicas(ctx, env, "", lo.ToPtr(int32(3)))
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal(int32(8)))
			})
		})

		DescribeTable("keeps the requested replicas when gpa is enabled but the workload does not exist",
			func(requested int32) {
				createGPAConfig(true)
				mockey.PatchConvey("workload absent", GinkgoT(), func() {
					mockLiveReplicas(nil)

					// 超出 GPA 范围也不调整，由 GPA 在工作负载创建后接管
					got, err := deployer.resolveReplicas(ctx, env, "", lo.ToPtr(requested))
					Expect(err).NotTo(HaveOccurred())
					Expect(got).To(Equal(requested))
				})
			},
			Entry("below minReplicas", int32(1)),
			Entry("within range", int32(5)),
			Entry("above maxReplicas", int32(20)),
		)

		It("returns error when reading the live workload fails", func() {
			createGPAConfig(true)
			mockey.PatchConvey("cluster unreachable", GinkgoT(), func() {
				mockey.Mock((*Deployer).getLiveReplicas).Return(nil, errors.New("cluster unreachable")).Build()

				_, err := deployer.resolveReplicas(ctx, env, "", lo.ToPtr(int32(3)))
				Expect(err).To(MatchError(ContainSubstring("cluster unreachable")))
			})
		})
	})

	Context("when replicas is not specified", func() {
		It("uses the live replicas when the workload exists", func() {
			mockey.PatchConvey("workload exists", GinkgoT(), func() {
				mockLiveReplicas(lo.ToPtr(int32(5)))

				got, err := deployer.resolveReplicas(ctx, env, "lane-a", nil)
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal(int32(5)))
			})
		})

		It("uses the env effective spec when the workload does not exist", func() {
			createSpec(2, lo.ToPtr(int32(4)))
			mockey.PatchConvey("workload absent", GinkgoT(), func() {
				mockLiveReplicas(nil)

				got, err := deployer.resolveReplicas(ctx, env, "", nil)
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal(int32(4)))
			})
		})

		It("falls back to the default spec when the env has no override", func() {
			createSpec(2, nil)
			mockey.PatchConvey("workload absent", GinkgoT(), func() {
				mockLiveReplicas(nil)

				got, err := deployer.resolveReplicas(ctx, env, "", nil)
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal(int32(2)))
			})
		})

		It("uses the live replicas when gpa is enabled and the workload exists", func() {
			createGPAConfig(true)
			mockey.PatchConvey("workload scaled out by gpa", GinkgoT(), func() {
				mockLiveReplicas(lo.ToPtr(int32(8)))

				got, err := deployer.resolveReplicas(ctx, env, "", nil)
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal(int32(8)))
			})
		})

		It("uses the env effective spec when gpa is enabled but the workload does not exist", func() {
			createGPAConfig(true)
			createSpec(1, nil)
			mockey.PatchConvey("workload absent", GinkgoT(), func() {
				mockLiveReplicas(nil)

				// 规格中的副本数低于 GPA 的 minReplicas 也不调整
				got, err := deployer.resolveReplicas(ctx, env, "", nil)
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal(int32(1)))
			})
		})
	})
})

var _ = Describe("getLiveReplicas", func() {
	var (
		ctx      context.Context
		db       *mongo.Database
		env      *bkmsenv.Environment
		deployer *Deployer
		appID    string
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		appID = "app-" + stringx.Random(6)
		env = &bkmsenv.Environment{Name: "prod"}
		deployer = &Deployer{db: db, app: &bkmsapp.Application{ID: appID}}
		records := store.Of(db, RecordMeta)
		DeferCleanup(func() { _, _ = records.DeleteMany(ctx, store.Where("appID", appID)) })
	})

	It("returns nil when the env has never been deployed", func() {
		got, err := deployer.getLiveReplicas(ctx, env, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(BeNil())
	})

	It("uses the app workspace and target cluster when reading the live workload", func() {
		deployer.app.WorkspaceID = "ws-demo"
		env.Cluster.ClusterID = "BCS-K8S-00001"
		Expect(store.Of(db, RecordMeta).Create(ctx, &Record{
			AppID: appID, EnvName: env.Name, Status: StatusDeployed, WorkloadKind: k8skind.GameDeploy,
			ResourceKeys: ResourceKeys{{Kind: k8skind.GameDeploy, Name: "demo"}},
		})).To(Succeed())

		// 在解析工作空间配置时返回错误，确认不会回退到平台配置发起请求
		configErr := errors.New("workspace cluster unavailable")
		mock := mockey.Mock(cluster.NewConfigForWorkspace).To(func(
			_ context.Context, workspaceID, clusterID string,
		) (*cluster.Config, error) {
			Expect(workspaceID).To(Equal(deployer.app.WorkspaceID))
			Expect(clusterID).To(Equal(env.Cluster.ClusterID))
			return nil, configErr
		}).Build()
		DeferCleanup(mock.UnPatch)

		_, err := deployer.getLiveWorkload(ctx, env, "")
		Expect(err).To(MatchError(configErr))
	})

	It("returns nil when the latest deployment has been uninstalled", func() {
		Expect(store.Of(db, RecordMeta).Create(ctx, &Record{
			AppID:        appID,
			EnvName:      env.Name,
			Status:       StatusUninstalled,
			WorkloadKind: k8skind.GameDeploy,
			ResourceKeys: ResourceKeys{{Kind: k8skind.GameDeploy, Name: "demo"}},
		})).To(Succeed())

		got, err := deployer.getLiveReplicas(ctx, env, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(BeNil())
	})
})
