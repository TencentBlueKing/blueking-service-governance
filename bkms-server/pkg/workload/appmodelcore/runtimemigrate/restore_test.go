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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

var _ = Describe("Restorer", func() {
	var (
		ctx        context.Context
		fixture    *dbFixture
		loader     *runtimemigrate.Loader
		backfiller *runtimemigrate.Backfiller
		restorer   *runtimemigrate.Restorer
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		fixture = newDBFixture()
		loader = runtimemigrate.NewLoader(fixture.db)
		backfiller = runtimemigrate.NewBackfiller(fixture.db)
		restorer = runtimemigrate.NewRestorer(fixture.db)
	})

	createBackupAndMigrate := func() *runtimemigrate.BackupManifest {
		loaded, err := loader.Load(context.Background(), runtimemigrate.ScopeFilter{})
		Expect(err).NotTo(HaveOccurred())
		plan, err := runtimemigrate.BuildPlan(
			loaded, runtimemigrate.ScopeFilter{}, runtimemigrate.PlanOptions{TAFLanguage: "cpp"}, 20,
		)
		Expect(err).NotTo(HaveOccurred())
		manifest := runtimemigrate.BuildBackupManifest(plan, time.Now().UTC())
		_, err = backfiller.Run(context.Background(), manifest.Entries, runtimemigrate.BackfillOptions{Execute: true})
		Expect(err).NotTo(HaveOccurred())
		return manifest
	}

	It(
		"restores migrated apps conditionally while preserving post-migration user edits and leaving blank/helm untouched",
		func() {
			fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-1", "go", "go")
			fixture.insertLegacyTaf(ctx, "ws-1", "taf-1")
			fixture.insertNativeBKMSApp(ctx, "ws-1", "blank-1", appruntime.FrameworkBlank, appruntime.LanguageGo)
			fixture.insertHelmApp(ctx, "ws-1", "helm-1", bkmsapp.AppTypeHelm)

			manifest := createBackupAndMigrate()

			// 模拟迁移后用户修改了 displayName、visibleEnvNames 和启动命令（不涉及技术栈字段）。
			Expect(fixture.appStore.Update(ctx,
				map[string]any{"displayName": "UserEditedName", "visibleEnvNames": []string{"prod"}},
				bkmsapp.ByID("trpc-1"),
			)).To(Succeed())
			Expect(fixture.modelStore.Update(ctx,
				map[string]any{"workload.command": []string{"/bin/new-cmd"}},
				appmodel.ByApp("trpc-1"),
			)).To(Succeed())

			// 1. Dry-run 不写库
			dryReport, err := restorer.Run(
				context.Background(),
				manifest,
				runtimemigrate.RestoreOptions{Execute: false},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(dryReport.DryRun).To(Equal(2))
			Expect(dryReport.NotApplicable).To(Equal(2))

			stillMigrated, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-1"))
			Expect(err).NotTo(HaveOccurred())
			Expect(stillMigrated.Type).To(Equal(bkmsapp.AppTypeBKMSApp))

			// 2. Execute 执行条件回滚
			execReport, err := restorer.Run(
				context.Background(),
				manifest,
				runtimemigrate.RestoreOptions{Execute: true},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(execReport.Applied).To(Equal(2))
			Expect(execReport.NotApplicable).To(Equal(2))

			// 验证 trpc-1 恢复为旧字段，同时保留了迁移后的用户编辑
			appTrpc, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-1"))
			Expect(err).NotTo(HaveOccurred())
			Expect(appTrpc.Type).To(Equal(bkmsapp.AppTypeTRPC))
			Expect(appTrpc.Framework).To(BeEmpty())
			Expect(appTrpc.Language).To(BeEmpty())
			Expect(appTrpc.DisplayName).To(Equal("UserEditedName"))
			Expect(appTrpc.VisibleEnvNames).To(Equal([]string{"prod"}))

			modelTrpc, err := fixture.modelStore.Get(ctx, appmodel.ByApp("trpc-1"))
			Expect(err).NotTo(HaveOccurred())
			Expect(modelTrpc.Workload.FrameworkConfigVersion).To(Equal(0))
			Expect(modelTrpc.Workload.Command).To(Equal([]string{"/bin/new-cmd"}))

			// 验证 taf-1 恢复为 type=taf 且清空 language/framework
			appTaf, err := fixture.appStore.Get(ctx, bkmsapp.ByID("taf-1"))
			Expect(err).NotTo(HaveOccurred())
			Expect(appTaf.Type).To(Equal(bkmsapp.AppTypeTAF))
			Expect(appTaf.Framework).To(BeEmpty())
			Expect(appTaf.Language).To(BeEmpty())

			// 验证原生 blank 与 helm 保持不变
			appBlank, err := fixture.appStore.Get(ctx, bkmsapp.ByID("blank-1"))
			Expect(err).NotTo(HaveOccurred())
			Expect(appBlank.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
			Expect(appBlank.Framework).To(Equal(appruntime.FrameworkBlank))

			// 3. 幂等重跑
			rerun, err := restorer.Run(context.Background(), manifest, runtimemigrate.RestoreOptions{Execute: true})
			Expect(err).NotTo(HaveOccurred())
			Expect(rerun.Applied).To(Equal(0))
			Expect(rerun.AlreadyRestored).To(Equal(2))
		},
	)

	It("refuses to overwrite apps whose migrated tech stack or frameworkConfig was modified post-migration", func() {
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-mod-app", "go", "go")
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-mod-cfg", "go", "go")
		manifest := createBackupAndMigrate()

		// 修改 Application.language 使其偏离迁移目标
		Expect(fixture.appStore.Update(ctx,
			map[string]any{"language": "cpp"},
			bkmsapp.ByID("trpc-mod-app"),
		)).To(Succeed())

		// 修改 AppModel.workload.frameworkConfig 使其非空
		Expect(fixture.modelStore.Update(ctx,
			map[string]any{"workload.frameworkConfig": map[string]any{"custom": "v"}},
			appmodel.ByApp("trpc-mod-cfg"),
		)).To(Succeed())

		report, err := restorer.Run(context.Background(), manifest, runtimemigrate.RestoreOptions{Execute: true})
		Expect(err).NotTo(HaveOccurred())
		Expect(report.SkippedModified).To(Equal(2))
		Expect(report.Applied).To(Equal(0))

		// 两者都未被覆盖
		a1, err := fixture.appStore.Get(ctx, bkmsapp.ByID("trpc-mod-app"))
		Expect(err).NotTo(HaveOccurred())
		Expect(a1.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
		Expect(a1.Language).To(Equal("cpp"))

		m2, err := fixture.modelStore.Get(ctx, appmodel.ByApp("trpc-mod-cfg"))
		Expect(err).NotTo(HaveOccurred())
		Expect(m2.Workload.FrameworkConfig).To(Equal(map[string]any{"custom": "v"}))
	})

	It("supports scoped restore across multiple tenants", func() {
		ctxA := tenant.WithTenantID(context.Background(), "tenant-a")
		ctxB := tenant.WithTenantID(context.Background(), "tenant-b")
		fixture.insertLegacyTrpc(ctxA, "ws-a", "app-a", "go", "go")
		fixture.insertLegacyTrpc(ctxB, "ws-b", "app-b", "cpp", "cpp")
		manifest := createBackupAndMigrate()

		// 只回滚 tenant-a 的 app-a
		report, err := restorer.Run(context.Background(), manifest, runtimemigrate.RestoreOptions{
			Execute: true,
			Filter:  runtimemigrate.ScopeFilter{AppIDs: []string{"app-a"}},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(report.Applied).To(Equal(1))

		a, err := fixture.appStore.Get(ctxA, bkmsapp.ByID("app-a"))
		Expect(err).NotTo(HaveOccurred())
		Expect(a.Type).To(Equal(bkmsapp.AppTypeTRPC))

		b, err := fixture.appStore.Get(ctxB, bkmsapp.ByID("app-b"))
		Expect(err).NotTo(HaveOccurred())
		Expect(b.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
	})

	It("returns an error when restore encounters DB failures even with default StopOnError", func() {
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-fail-1", "go", "go")
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-fail-2", "go", "go")
		manifest := createBackupAndMigrate()

		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()

		report, err := restorer.Run(canceledCtx, manifest, runtimemigrate.RestoreOptions{
			Execute: true,
		})
		Expect(err).To(HaveOccurred())
		Expect(report.Failed).To(Equal(2))
		Expect(report.TotalEntries).To(Equal(2))
	})
})
