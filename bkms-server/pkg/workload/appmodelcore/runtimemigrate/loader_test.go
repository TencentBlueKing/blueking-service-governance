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

package runtimemigrate_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

var _ = Describe("Loader", func() {
	var (
		ctx     context.Context
		fixture *dbFixture
		loader  *runtimemigrate.Loader
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		fixture = newDBFixture()
		loader = runtimemigrate.NewLoader(fixture.db)
	})

	It("loads apps across multiple tenants, detects orphan app models, and loads canonical files on demand", func() {
		// 租户 A：带残留 fileContent 的 tRPC 应用 + 孤儿 AppModel
		ctxA := tenant.WithTenantID(context.Background(), "tenant-a")
		_, mA, defA := fixture.insertLegacyTrpc(ctxA, "ws-a", "app-a-1", "go", "go")
		mA.Workload.TrpcConfig.FileContent = "server:\n  app: demo"
		Expect(fixture.modelStore.Replace(ctxA, mA, appmodel.ByApp(mA.AppID))).To(Succeed())
		fixture.insertDefaultFile(ctxA, "app-a-1", defA.ID, "server:\n  app: demo")

		Expect(fixture.modelStore.Create(ctxA, &appmodel.AppModel{
			AppID:    "orphan-model-a",
			Workload: appmodel.Workload{Type: appmodel.WorkloadTypeTrpc, Name: "orphan-model-a"},
		})).To(Succeed())

		// 租户 B：无残留 fileContent 的 TAF 应用与 Helm 应用
		ctxB := tenant.WithTenantID(context.Background(), "tenant-b")
		_, _, defB := fixture.insertLegacyTaf(ctxB, "ws-b", "app-b-1")
		fixture.insertDefaultFile(ctxB, "app-b-1", defB.ID, "<taf/>")
		fixture.insertHelmApp(ctxB, "ws-b", "app-b-helm", bkmsapp.AppTypeHelm)

		// 运维命令 ctx 不带租户，Loader 必须通过 TenantAll 跨租户读取。
		loaded, err := loader.Load(context.Background(), runtimemigrate.ScopeFilter{})
		Expect(err).NotTo(HaveOccurred())
		Expect(loaded.Records).To(HaveLen(3))
		Expect(loaded.OrphanAppModelIDs).To(Equal([]string{"orphan-model-a"}))

		ids := lo.Map(loaded.Records, func(r runtimemigrate.AppRecord, _ int) string { return r.App.ID })
		Expect(ids).To(Equal([]string{"app-a-1", "app-b-1", "app-b-helm"}))

		// app-a-1 有残留 fileContent -> 加载默认环境文件；app-b-1 无残留 -> 不加载默认环境文件。
		Expect(loaded.Records[0].App.TenantID).To(Equal("tenant-a"))
		Expect(loaded.Records[0].DefaultFrameworkFiles).To(HaveLen(1))
		Expect(loaded.Records[1].App.TenantID).To(Equal("tenant-b"))
		Expect(loaded.Records[1].DefaultFrameworkFiles).To(BeEmpty())
	})

	It("supports workspace and appID filtering and fails on missing requested appID", func() {
		fixture.insertLegacyTrpc(ctx, "ws-1", "app-1", "go", "go")
		fixture.insertLegacyTrpc(ctx, "ws-2", "app-2", "cpp", "cpp")

		byWS, err := loader.Load(context.Background(), runtimemigrate.ScopeFilter{WorkspaceID: "ws-2"})
		Expect(err).NotTo(HaveOccurred())
		Expect(byWS.Records).To(HaveLen(1))
		Expect(byWS.Records[0].App.ID).To(Equal("app-2"))
		Expect(byWS.OrphanAppModelIDs).To(BeEmpty())

		byID, err := loader.Load(context.Background(), runtimemigrate.ScopeFilter{AppIDs: []string{"app-1"}})
		Expect(err).NotTo(HaveOccurred())
		Expect(byID.Records).To(HaveLen(1))
		Expect(byID.Records[0].App.ID).To(Equal("app-1"))

		_, err = loader.Load(context.Background(), runtimemigrate.ScopeFilter{AppIDs: []string{"missing-app"}})
		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError(bkmsapp.ErrAppNotFound))
	})
})
