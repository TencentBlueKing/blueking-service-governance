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
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

var _ = Describe("Verifier", func() {
	var (
		ctx        context.Context
		fixture    *dbFixture
		loader     *runtimemigrate.Loader
		backfiller *runtimemigrate.Backfiller
		verifier   *runtimemigrate.Verifier
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		fixture = newDBFixture()
		loader = runtimemigrate.NewLoader(fixture.db)
		backfiller = runtimemigrate.NewBackfiller(fixture.db)
		verifier = runtimemigrate.NewVerifier(fixture.db)
	})

	It("passes after full backfill including backup manifest and mount-path cross-checks", func() {
		fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-1", "go", "go")
		fixture.insertLegacyTaf(ctx, "ws-1", "taf-1")
		fixture.insertNativeBKMSApp(ctx, "ws-1", "blank-1", appruntime.FrameworkBlank, appruntime.LanguagePython)
		fixture.insertHelmApp(ctx, "ws-1", "helm-1", bkmsapp.AppTypeHelm)

		loaded, err := loader.Load(context.Background(), runtimemigrate.ScopeFilter{})
		Expect(err).NotTo(HaveOccurred())
		plan, err := runtimemigrate.BuildPlan(
			loaded, runtimemigrate.ScopeFilter{}, runtimemigrate.PlanOptions{TAFLanguage: "cpp"}, 20,
		)
		Expect(err).NotTo(HaveOccurred())
		manifest := runtimemigrate.BuildBackupManifest(plan, time.Now().UTC())

		_, err = backfiller.Run(context.Background(), manifest.Entries, runtimemigrate.BackfillOptions{Execute: true})
		Expect(err).NotTo(HaveOccurred())

		report, err := verifier.Verify(context.Background(), runtimemigrate.ScopeFilter{}, manifest)
		Expect(err).NotTo(HaveOccurred())
		Expect(report.Passed).To(BeTrue())
		Expect(report.VerifiedBKMSApps).To(Equal(3))
		Expect(report.HelmAgonesApps).To(Equal(1))
		Expect(report.RemainingLegacyApps).To(Equal(0))
		Expect(report.OutOfCatalogLanguageApps).To(Equal(0))
		Expect(report.FrameworkDefViolations).To(Equal(0))
		Expect(report.BackupTargetCount).To(Equal(2))
		Expect(report.BackupVerifiedCount).To(Equal(2))
		Expect(report.MountPathMismatches).To(Equal(0))
	})

	It(
		"detects remaining legacy apps, out-of-catalog languages, missing version, and framework def violations",
		func() {
			// 1. 仍为旧 type=trpc
			fixture.insertLegacyTrpc(ctx, "ws-1", "still-legacy", "go", "go")

			// 2. 目录外语言 java
			fixture.insertNativeBKMSApp(ctx, "ws-1", "bad-lang", appruntime.FrameworkTRPC, "java")

			// 3. 缺 frameworkConfigVersion
			fixture.insertNativeBKMSApp(ctx, "ws-1", "no-ver", appruntime.FrameworkTRPC, appruntime.LanguageGo)
			Expect(fixture.modelStore.Update(ctx,
				map[string]any{"workload.frameworkConfigVersion": 0},
				appmodel.ByApp("no-ver"),
			)).To(Succeed())

			// 4. 多条 framework def
			fixture.insertNativeBKMSApp(ctx, "ws-1", "multi-def", appruntime.FrameworkTRPC, appruntime.LanguageGo)
			fixture.insertFrameworkDef(ctx, "multi-def", "extra.yaml", "/usr/local/trpc/bin")

			report, err := verifier.Verify(context.Background(), runtimemigrate.ScopeFilter{}, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(report.Passed).To(BeFalse())
			Expect(report.RemainingLegacyApps).To(Equal(1))
			Expect(report.OutOfCatalogLanguageApps).To(Equal(1))
			Expect(report.FrameworkDefViolations).To(Equal(1))

			codes := lo.Map(report.Failures, func(f runtimemigrate.VerifyFailure, _ int) string { return f.Code })
			Expect(codes).To(ContainElements(
				runtimemigrate.IssueLegacyTypeRemaining,
				runtimemigrate.IssueOutOfCatalogLanguage,
				runtimemigrate.IssueFrameworkConfigVersionMissing,
				runtimemigrate.IssueMultipleFrameworkDefs,
			))
		},
	)

	It("detects mount path drift against pre-migration backup manifest", func() {
		_, _, def := fixture.insertLegacyTrpc(ctx, "ws-1", "trpc-drift", "go", "go")
		loaded, err := loader.Load(context.Background(), runtimemigrate.ScopeFilter{})
		Expect(err).NotTo(HaveOccurred())
		plan, err := runtimemigrate.BuildPlan(loaded, runtimemigrate.ScopeFilter{}, runtimemigrate.PlanOptions{}, 20)
		Expect(err).NotTo(HaveOccurred())
		manifest := runtimemigrate.BuildBackupManifest(plan, time.Now().UTC())

		_, err = backfiller.Run(context.Background(), manifest.Entries, runtimemigrate.BackfillOptions{Execute: true})
		Expect(err).NotTo(HaveOccurred())

		// 故意修改框架 def 挂载目录，验证交叉核对能捕获路径偏移
		Expect(fixture.defStore.Update(ctx,
			map[string]any{"mountDir": "/opt/drifted"},
			store.ByID(def.ID),
		)).To(Succeed())

		report, err := verifier.Verify(context.Background(), runtimemigrate.ScopeFilter{}, manifest)
		Expect(err).NotTo(HaveOccurred())
		Expect(report.Passed).To(BeFalse())
		Expect(report.MountPathMismatches).To(Equal(1))
		Expect(lo.Map(report.Failures, func(f runtimemigrate.VerifyFailure, _ int) string { return f.Code })).
			To(ContainElement(runtimemigrate.IssueBackupMountPathMismatch))
	})
})
