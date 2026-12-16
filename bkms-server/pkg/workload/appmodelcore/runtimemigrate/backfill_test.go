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

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

var _ = Describe("Backfiller", func() {
	var (
		ctx        context.Context
		fixture    *dbFixture
		loader     *runtimemigrate.Loader
		backfiller *runtimemigrate.Backfiller
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		fixture = newDBFixture()
		loader = runtimemigrate.NewLoader(fixture.db)
		backfiller = runtimemigrate.NewBackfiller(fixture.db)
	})

	loadPlan := func(opts runtimemigrate.PlanOptions) *runtimemigrate.MigrationPlan {
		loaded, err := loader.Load(context.Background(), runtimemigrate.ScopeFilter{})
		Expect(err).NotTo(HaveOccurred())
		plan, err := runtimemigrate.BuildPlan(loaded, runtimemigrate.ScopeFilter{}, opts, 20)
		Expect(err).NotTo(HaveOccurred())
		return plan
	}

	It(
		"does not write in dry-run mode and migrates trpc/taf on execute while keeping legacy fields and helm intact",
		func() {
			fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-go", "go", "go")
			fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-cpp-only-model", "", "cpp")
			fixture.insertLegacyTaf(ctx, "ws-1", "taf-cpp")
			fixture.insertNativeBKMSApp(ctx, "ws-1", "blank-go", appruntime.FrameworkBlank, appruntime.LanguageGo)
			fixture.insertHelmApp(ctx, "ws-1", "helm-1", bkmsapp.AppTypeHelm)
			// 制造一个语言冲突应用，确保被隔离不写入
			fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-conflict", "go", "cpp")

			plan := loadPlan(runtimemigrate.PlanOptions{TAFLanguage: "cpp"})

			// 1. Dry-run 不改库
			dryReport, err := backfiller.Run(
				context.Background(),
				plan.Plans,
				runtimemigrate.BackfillOptions{Execute: false},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(dryReport.DryRun).To(Equal(3))
			Expect(dryReport.AlreadyMigrated).To(Equal(1))
			Expect(dryReport.Skipped).To(Equal(1))
			Expect(dryReport.Conflicts).To(Equal(1))

			unchanged, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-go"))
			Expect(err).NotTo(HaveOccurred())
			Expect(unchanged.Type).To(Equal(bkmsapp.AppTypeTRPC))

			// 2. Execute 落库
			execReport, err := backfiller.Run(context.Background(), plan.Plans, runtimemigrate.BackfillOptions{
				Execute: true,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(execReport.Applied).To(Equal(3))
			Expect(execReport.AlreadyMigrated).To(Equal(1))
			Expect(execReport.Skipped).To(Equal(1))
			Expect(execReport.Conflicts).To(Equal(1))

			// 验证 trpc-go：新字段落库，旧字段（trpcSpec / workload.type / trpcConfig）与用户字段保留
			appGo, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-go"))
			Expect(err).NotTo(HaveOccurred())
			Expect(appGo.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
			Expect(appGo.Framework).To(Equal(appruntime.FrameworkTRPC))
			Expect(appGo.Language).To(Equal(appruntime.LanguageGo))
			Expect(appGo.DisplayName).To(Equal("Display-trpc-go"))
			Expect(appGo.TrpcSpec).NotTo(BeNil())
			Expect(appGo.TrpcSpec.Language).To(Equal("go"))

			modelGo, err := fixture.modelStore.Get(ctx, appmodel.ByApp("trpc-go"))
			Expect(err).NotTo(HaveOccurred())
			Expect(modelGo.Workload.FrameworkConfigVersion).To(Equal(1))
			Expect(modelGo.Workload.Type).To(Equal(appmodel.WorkloadTypeTrpc))
			Expect(modelGo.Workload.Command).To(Equal([]string{"/bin/app"}))

			// 验证单侧语言来源的 trpc-cpp-only-model
			appCpp, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-cpp-only-model"))
			Expect(err).NotTo(HaveOccurred())
			Expect(appCpp.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
			Expect(appCpp.Framework).To(Equal(appruntime.FrameworkTRPC))
			Expect(appCpp.Language).To(Equal(appruntime.LanguageCpp))

			// 验证 TAF
			appTaf, err := fixture.appStore.Get(ctx, bkmsapp.ByID("taf-cpp"))
			Expect(err).NotTo(HaveOccurred())
			Expect(appTaf.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
			Expect(appTaf.Framework).To(Equal(appruntime.FrameworkTAF))
			Expect(appTaf.Language).To(Equal(appruntime.LanguageCpp))

			// 验证冲突应用与 Helm 应用未被修改
			conflictApp, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-conflict"))
			Expect(err).NotTo(HaveOccurred())
			Expect(conflictApp.Type).To(Equal(bkmsapp.AppTypeTRPC))

			helmApp, err := fixture.appStore.Get(ctx, bkmsapp.ByID("helm-1"))
			Expect(err).NotTo(HaveOccurred())
			Expect(helmApp.Type).To(Equal(bkmsapp.AppTypeHelm))

			// 3. 幂等重跑（复用同一份旧 plan / manifest）
			rerun, err := backfiller.Run(
				context.Background(),
				plan.Plans,
				runtimemigrate.BackfillOptions{Execute: true},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(rerun.Applied).To(Equal(0))
			Expect(rerun.AlreadyMigrated).To(Equal(4))
			Expect(rerun.Conflicts).To(Equal(1))
		},
	)

	It("resumes cleanly after a mid-way crash where AppModel is already v1 but Application is still legacy", func() {
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-resume", "go", "go")
		plan := loadPlan(runtimemigrate.PlanOptions{})

		// 模拟上次执行只完成了第一步（AppModel 已写入 frameworkConfigVersion=1），Application 未更新。
		Expect(fixture.modelStore.Update(ctx,
			map[string]any{"workload.frameworkConfigVersion": 1},
			appmodel.ByApp("trpc-resume"),
		)).To(Succeed())

		report, err := backfiller.Run(context.Background(), plan.Plans, runtimemigrate.BackfillOptions{Execute: true})
		Expect(err).NotTo(HaveOccurred())
		Expect(report.Applied).To(Equal(1))

		app, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-resume"))
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
		Expect(app.Framework).To(Equal(appruntime.FrameworkTRPC))
		Expect(app.Language).To(Equal(appruntime.LanguageGo))
	})

	It("skips concurrent AppModel changes and compensates AppModel when Application changes concurrently", func() {
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-conc-model", "go", "go")
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-conc-app", "go", "go")
		plan := loadPlan(runtimemigrate.PlanOptions{})

		// 1. 模拟 trpc-conc-model 的 workload.trpcConfig.language 被并发改写
		Expect(fixture.modelStore.Update(ctx,
			map[string]any{"workload.trpcConfig.language": "cpp"},
			appmodel.ByApp("trpc-conc-model"),
		)).To(Succeed())

		// 2. 模拟 trpc-conc-app 的 Application.trpcSpec.language 被并发改写
		Expect(fixture.appStore.Update(ctx,
			map[string]any{"trpcSpec.language": "cpp"},
			bkmsapp.ByID("trpc-conc-app"),
		)).To(Succeed())

		report, err := backfiller.Run(context.Background(), plan.Plans, runtimemigrate.BackfillOptions{
			Execute:        true,
			FailOnConflict: true,
		})
		Expect(err).To(HaveOccurred())
		Expect(report.ConcurrentConflict).To(Equal(2))

		// trpc-conc-model 的 Application 保持原状
		a1, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-conc-model"))
		Expect(err).NotTo(HaveOccurred())
		Expect(a1.Type).To(Equal(bkmsapp.AppTypeTRPC))

		// trpc-conc-app 的 Step 1 应已被自动补偿回滚（frameworkConfigVersion 恢复为 0）
		m2, err := fixture.modelStore.Get(ctx, appmodel.ByApp("trpc-conc-app"))
		Expect(err).NotTo(HaveOccurred())
		Expect(m2.Workload.FrameworkConfigVersion).To(Equal(0))
		Expect(report.Items[0].Compensated).To(BeTrue())
	})

	It("skips concurrent frameworkConfig changes without overwriting them", func() {
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-conc-cfg", "go", "go")
		plan := loadPlan(runtimemigrate.PlanOptions{})

		// 模拟备份后仅 workload.frameworkConfig 被并发写入（含嵌套结构），version/type/language 未变
		Expect(fixture.modelStore.Update(ctx,
			map[string]any{"workload.frameworkConfig": map[string]any{"nested": map[string]any{"k": "v"}}},
			appmodel.ByApp("trpc-conc-cfg"),
		)).To(Succeed())

		report, err := backfiller.Run(context.Background(), plan.Plans, runtimemigrate.BackfillOptions{
			Execute: true,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(report.ConcurrentConflict).To(Equal(1))
		Expect(report.Applied).To(Equal(0))

		// 确认并发写入的 frameworkConfig 未被覆盖，Application 也保持原状
		m, err := fixture.modelStore.Get(ctx, appmodel.ByApp("trpc-conc-cfg"))
		Expect(err).NotTo(HaveOccurred())
		Expect(m.Workload.FrameworkConfig).To(HaveKey("nested"))
		Expect(m.Workload.FrameworkConfigVersion).To(Equal(0))

		a, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-conc-cfg"))
		Expect(err).NotTo(HaveOccurred())
		Expect(a.Type).To(Equal(bkmsapp.AppTypeTRPC))
	})

	It("returns an error when any entry fails even with default StopOnError and FailOnConflict", func() {
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-ok", "go", "go")
		plan := loadPlan(runtimemigrate.PlanOptions{})

		badEntry := runtimemigrate.BackupEntry{
			AppID:       "trpc-broken",
			TenantID:    "default",
			WorkspaceID: "ws-1",
			Action:      runtimemigrate.ActionBackfill,
			Target:      nil,
		}
		entries := append([]runtimemigrate.BackupEntry{badEntry}, plan.Plans...)

		// 默认 StopOnError=false、FailOnConflict=false：出错后继续处理剩余条目，但最终仍返回非 nil 错误
		report, err := backfiller.Run(context.Background(), entries, runtimemigrate.BackfillOptions{
			Execute: true,
		})
		Expect(err).To(HaveOccurred())
		Expect(report.Failed).To(Equal(1))
		Expect(report.Applied).To(Equal(1))

		a, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-ok"))
		Expect(err).NotTo(HaveOccurred())
		Expect(a.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
	})

	It("preserves multi-tenant isolation across tenants", func() {
		ctxA := tenant.WithTenantID(context.Background(), "tenant-a")
		ctxB := tenant.WithTenantID(context.Background(), "tenant-b")
		fixture.insertLegacyTrpc(ctxA, "ws-a", "app-a", "go", "go")
		fixture.insertLegacyTrpc(ctxB, "ws-b", "app-b", "cpp", "cpp")

		plan := loadPlan(runtimemigrate.PlanOptions{})

		report, err := backfiller.Run(context.Background(), plan.Plans, runtimemigrate.BackfillOptions{
			Execute: true,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(report.Applied).To(Equal(2))

		a, err := fixture.appStore.Get(ctxA, bkmsapp.ByID("app-a"))
		Expect(err).NotTo(HaveOccurred())
		Expect(a.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
		Expect(a.TenantID).To(Equal("tenant-a"))

		b, err := fixture.appStore.Get(ctxB, bkmsapp.ByID("app-b"))
		Expect(err).NotTo(HaveOccurred())
		Expect(b.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
		Expect(b.TenantID).To(Equal("tenant-b"))

		// 确认跨租户读取时 tenantID 未被篡改
		all, err := fixture.appStore.List(context.Background(), store.TenantAll())
		Expect(err).NotTo(HaveOccurred())
		Expect(all).To(HaveLen(2))
	})
})
