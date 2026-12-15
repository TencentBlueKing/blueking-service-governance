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

package migration

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

var _ = Describe("app_runtime_migrate CLI", func() {
	var (
		ctx        context.Context
		db         *mongo.Database
		appStore   *bkmsapp.ApplicationStore
		modelStore *appmodel.AppModelStore
		defStore   *appcfg.AppConfigFileDefStore
	)

	execCmd := func(args ...string) (string, error) {
		cmd := newAppRuntimeMigrateCmd(func(_ context.Context, _ string) (*mongo.Database, error) {
			return db, nil
		})
		var buf bytes.Buffer
		cmd.SetOut(&buf)
		cmd.SetErr(&buf)
		cmd.SetArgs(append([]string{"--srvCfg", "dummy.yaml"}, args...))
		err := cmd.Execute()
		return buf.String(), err
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		Expect(testutil.CleanupMetaColl(bkmsapp.AppMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(appmodel.AppModelMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(appcfg.AppConfigFileDefMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(appcfg.AppConfigFileMeta)).To(Succeed())

		db = testutil.NewDB(GinkgoT())
		appStore = store.Of(db, bkmsapp.AppMeta)
		modelStore = store.Of(db, appmodel.AppModelMeta)
		defStore = store.Of(db, appcfg.AppConfigFileDefMeta)

		Expect(appStore.Create(ctx, &bkmsapp.Application{
			ID:          "cli-trpc",
			WorkspaceID: "ws-cli",
			Name:        "cli-trpc",
			DisplayName: "cli-trpc",
			Type:        bkmsapp.AppTypeTRPC,
			TrpcSpec:    &bkmsapp.TrpcSpec{Language: "go"},
		})).To(Succeed())
		Expect(modelStore.Create(ctx, &appmodel.AppModel{
			AppID: "cli-trpc",
			Workload: appmodel.Workload{
				Type:       appmodel.WorkloadTypeTrpc,
				Name:       "cli-trpc",
				TrpcConfig: appmodel.TrpcConfig{Language: "go"},
			},
		})).To(Succeed())
		Expect(defStore.Create(ctx, &appcfg.AppConfigFileDef{
			ID:         bson.NewObjectID(),
			AppID:      "cli-trpc",
			Name:       "trpc_go.yaml",
			MountDir:   "/usr/local/trpc/bin",
			ConfigKind: appcfg.ConfigKindFramework,
		})).To(Succeed())

		Expect(appStore.Create(ctx, &bkmsapp.Application{
			ID:          "cli-taf",
			WorkspaceID: "ws-cli",
			Name:        "cli-taf",
			DisplayName: "cli-taf",
			Type:        bkmsapp.AppTypeTAF,
		})).To(Succeed())
		Expect(modelStore.Create(ctx, &appmodel.AppModel{
			AppID: "cli-taf",
			Workload: appmodel.Workload{
				Type: appmodel.WorkloadTypeTaf,
				Name: "cli-taf",
			},
		})).To(Succeed())
		Expect(defStore.Create(ctx, &appcfg.AppConfigFileDef{
			ID:         bson.NewObjectID(),
			AppID:      "cli-taf",
			Name:       "config.conf",
			MountDir:   "/usr/local/taf/conf",
			ConfigKind: appcfg.ConfigKindFramework,
		})).To(Succeed())
	})

	It("completes the full M8 lifecycle: scan -> backup -> backfill -> verify -> restore", func() {
		backupPath := filepath.Join(GinkgoT().TempDir(), "m8-backup.json")

		// 1. scan
		scanOut, err := execCmd("scan", "--taf-language", "cpp")
		Expect(err).NotTo(HaveOccurred())
		var summary runtimemigrate.ScanSummary
		Expect(json.Unmarshal([]byte(scanOut), &summary)).To(Succeed())
		Expect(summary.Total).To(Equal(2))
		Expect(summary.ByAction[runtimemigrate.ActionBackfill]).To(Equal(2))
		Expect(summary.Blocking).To(Equal(0))

		// 2. backup
		_, err = execCmd("backup", "--taf-language", "cpp", "--output", backupPath)
		Expect(err).NotTo(HaveOccurred())
		manifest, err := runtimemigrate.LoadManifestFile(backupPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(manifest.Entries).To(HaveLen(2))

		// 3. verify before backfill fails
		_, err = execCmd("verify", "--backup-file", backupPath)
		Expect(err).To(HaveOccurred())

		// 4. backfill dry-run
		dryOut, err := execCmd("backfill", "--backup-file", backupPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(dryOut).To(ContainSubstring("dry-run only"))

		// 5. backfill --execute
		execOut, err := execCmd("backfill", "--backup-file", backupPath, "--execute", "--batch-size", "1")
		Expect(err).NotTo(HaveOccurred())
		var bfReport runtimemigrate.BackfillReport
		Expect(json.Unmarshal([]byte(execOut), &bfReport)).To(Succeed())
		Expect(bfReport.Applied).To(Equal(2))

		// 6. verify passes after backfill
		verifyOut, err := execCmd("verify", "--backup-file", backupPath)
		Expect(err).NotTo(HaveOccurred())
		var vReport runtimemigrate.VerifyReport
		Expect(json.Unmarshal([]byte(verifyOut), &vReport)).To(Succeed())
		Expect(vReport.Passed).To(BeTrue())
		Expect(vReport.BackupVerifiedCount).To(Equal(2))

		// 7. restore --execute rolls back cleanly
		restoreOut, err := execCmd("restore", "--backup-file", backupPath, "--execute")
		Expect(err).NotTo(HaveOccurred())
		var rReport runtimemigrate.RestoreReport
		Expect(json.Unmarshal([]byte(restoreOut), &rReport)).To(Succeed())
		Expect(rReport.Applied).To(Equal(2))

		// 8. verify fails again after rollback (back to legacy types)
		_, err = execCmd("verify")
		Expect(err).To(HaveOccurred())
	})

	It("rejects invalid flag combinations", func() {
		_, err := execCmd("scan", "--taf-language", "go")
		Expect(err).To(HaveOccurred())

		_, err = execCmd("backfill", "--backup-file", "a.json", "--auto-backup", "b.json")
		Expect(err).To(HaveOccurred())
	})
})
