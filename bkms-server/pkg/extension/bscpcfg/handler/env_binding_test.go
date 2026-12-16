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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	cfgmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/bscpcfg/model"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("resolveEnvWorkloadKind and toEnvBindingOutput", func() {
	snapshot := func(envName, workloadKind string) *cfgmodel.Snapshot {
		return &cfgmodel.Snapshot{
			Metadata: &cfgmodel.Metadata{
				AppID:        "app-1",
				WorkloadName: "demo",
				WorkloadKind: workloadKind,
			},
			EnvBinding: &cfgmodel.EnvBinding{
				AppID:   "app-1",
				EnvName: envName,
			},
		}
	}

	It("resolves GameDeployment dynamically for AppModel app on a regular cluster", func() {
		app := &bkmsapp.Application{
			ID:        "app-1",
			Type:      bkmsapp.AppTypeBKMSApp,
			Framework: appruntime.FrameworkTRPC,
			Language:  appruntime.LanguageGo,
		}
		env := &envmodel.Environment{Name: "dev", Cluster: envmodel.BizCluster{IsFederation: false}}

		kind := resolveEnvWorkloadKind(app, env)
		Expect(kind).To(Equal(k8skind.GameDeploy))
		Expect(toEnvBindingOutput(snapshot("dev", ""), kind).WorkloadKind).To(Equal(k8skind.GameDeploy))
	})

	It("resolves Deployment dynamically for AppModel app on a federation cluster", func() {
		app := &bkmsapp.Application{
			ID:        "app-1",
			Type:      bkmsapp.AppTypeBKMSApp,
			Framework: appruntime.FrameworkTRPC,
			Language:  appruntime.LanguageGo,
		}
		env := &envmodel.Environment{Name: "fed-prod", Cluster: envmodel.BizCluster{IsFederation: true}}

		kind := resolveEnvWorkloadKind(app, env)
		Expect(kind).To(Equal(k8skind.Deploy))
		Expect(toEnvBindingOutput(snapshot("fed-prod", ""), kind).WorkloadKind).To(Equal(k8skind.Deploy))
	})

	It("returns empty override and preserves stored Metadata.WorkloadKind for Helm apps", func() {
		app := &bkmsapp.Application{
			ID:   "app-1",
			Type: bkmsapp.AppTypeHelm,
		}
		env := &envmodel.Environment{Name: "dev", Cluster: envmodel.BizCluster{IsFederation: true}}

		kind := resolveEnvWorkloadKind(app, env)
		Expect(kind).To(BeEmpty())
		Expect(toEnvBindingOutput(snapshot("dev", k8skind.STS), kind).WorkloadKind).To(Equal(k8skind.STS))
	})

	Context("resolveEnvWorkloadKinds", func() {
		var (
			ctx    context.Context
			db     *mongo.Database
			h      *Handler
			envSvc *bkmsenv.EnvService
			ws     *workspace.Workspace
		)

		BeforeEach(func() {
			ctx = testutil.NewDefaultTenantContext()
			db = testutil.NewDB(GinkgoT())
			h = New(&storereg.Registry{DB: db})

			fxApp := fxtest.New(
				GinkgoT(),
				bkmsenv.FxModule,
				store.FxModule,
				fx.Populate(&envSvc),
			)
			fxApp.RequireStart()
			DeferCleanup(fxApp.RequireStop)

			ws = dbfactory.Workspace(ctx, store.Of(db, workspace.Meta))
		})

		It("resolves per-environment workload kinds in one batch for AppModel apps", func() {
			regularEnv := dbfactory.Env(ctx, envSvc, ws.ID)
			fedEnv := dbfactory.Env(ctx, envSvc, ws.ID)
			Expect(store.Of(db, envmodel.EnvMeta).Update(
				ctx,
				&envmodel.Environment{Cluster: envmodel.BizCluster{
					ClusterID:    fedEnv.Cluster.ClusterID,
					Namespace:    fedEnv.Cluster.Namespace,
					IsFederation: true,
				}},
				store.UpdateSelected("cluster"),
				store.ByID(fedEnv.ID),
			)).To(Succeed())

			app := &bkmsapp.Application{
				ID:          "app-batch",
				WorkspaceID: ws.ID,
				Type:        bkmsapp.AppTypeBKMSApp,
				Framework:   appruntime.FrameworkTRPC,
				Language:    appruntime.LanguageGo,
			}
			snapshots := []*cfgmodel.Snapshot{
				snapshot(regularEnv.Name, ""),
				snapshot(fedEnv.Name, ""),
			}

			kinds, err := h.resolveEnvWorkloadKinds(ctx, app, snapshots)
			Expect(err).NotTo(HaveOccurred())
			Expect(kinds[regularEnv.Name]).To(Equal(k8skind.GameDeploy))
			Expect(kinds[fedEnv.Name]).To(Equal(k8skind.Deploy))
		})

		It("skips lookup and returns nil for Helm apps", func() {
			app := &bkmsapp.Application{
				ID:          "helm-app",
				WorkspaceID: ws.ID,
				Type:        bkmsapp.AppTypeHelm,
			}
			kinds, err := h.resolveEnvWorkloadKinds(ctx, app, []*cfgmodel.Snapshot{snapshot("dev", k8skind.STS)})
			Expect(err).NotTo(HaveOccurred())
			Expect(kinds).To(BeNil())
		})
	})
})
