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
	"bytes"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

var _ = Describe("Manifest", func() {
	sampleManifest := func() *runtimemigrate.BackupManifest {
		return &runtimemigrate.BackupManifest{
			SchemaVersion: runtimemigrate.SchemaVersion,
			CreatedAt:     time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC),
			Entries: []runtimemigrate.BackupEntry{
				{
					AppID:       "app-a",
					TenantID:    "default",
					WorkspaceID: "ws-a",
					AppName:     "app-a",
					Action:      runtimemigrate.ActionBackfill,
					Original: runtimemigrate.OriginalState{
						App: runtimemigrate.AppOriginalState{Type: appruntime.AppTypeTRPC, TrpcSpecLanguage: "go"},
					},
					Target: &runtimemigrate.TargetState{
						AppType:                appruntime.AppTypeBKMSApp,
						Framework:              appruntime.FrameworkTRPC,
						Language:               appruntime.LanguageGo,
						FrameworkConfig:        map[string]any{},
						FrameworkConfigVersion: 1,
					},
				},
				{
					AppID:       "app-b",
					TenantID:    "tenant-2",
					WorkspaceID: "ws-b",
					AppName:     "app-b",
					Action:      runtimemigrate.ActionSkip,
					Original: runtimemigrate.OriginalState{
						App: runtimemigrate.AppOriginalState{Type: appruntime.AppTypeHelm},
					},
				},
			},
		}
	}

	It("round-trips through writer/reader and atomic file save/load", func() {
		m := sampleManifest()
		var buf bytes.Buffer
		Expect(runtimemigrate.WriteManifest(&buf, m)).To(Succeed())

		parsed, err := runtimemigrate.ReadManifest(&buf)
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.SchemaVersion).To(Equal(runtimemigrate.SchemaVersion))
		Expect(parsed.Entries).To(HaveLen(2))
		Expect(parsed.Entries[0].Target.Language).To(Equal(appruntime.LanguageGo))

		filePath := filepath.Join(GinkgoT().TempDir(), "nested", "backup.json")
		Expect(runtimemigrate.SaveManifestFile(filePath, m)).To(Succeed())

		loaded, err := runtimemigrate.LoadManifestFile(filePath)
		Expect(err).NotTo(HaveOccurred())
		Expect(loaded.Entries).To(HaveLen(2))
		Expect(loaded.Entries[1].TenantID).To(Equal("tenant-2"))
	})

	It("rejects invalid schema versions, duplicate appIDs, missing tenantID, and missing target", func() {
		badVer := sampleManifest()
		badVer.SchemaVersion = 99
		Expect(runtimemigrate.ValidateManifest(badVer)).To(HaveOccurred())

		dup := sampleManifest()
		dup.Entries[1].AppID = dup.Entries[0].AppID
		Expect(runtimemigrate.ValidateManifest(dup)).To(HaveOccurred())

		noTenant := sampleManifest()
		noTenant.Entries[0].TenantID = ""
		Expect(runtimemigrate.ValidateManifest(noTenant)).To(HaveOccurred())

		noTarget := sampleManifest()
		noTarget.Entries[0].Target = nil
		Expect(runtimemigrate.ValidateManifest(noTarget)).To(HaveOccurred())
	})

	It("filters entries by workspace and appIDs, and errors when requested appID is absent", func() {
		entries := sampleManifest().Entries

		wsFiltered, err := runtimemigrate.FilterManifestEntries(
			entries,
			runtimemigrate.ScopeFilter{WorkspaceID: "ws-b"},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(wsFiltered).To(HaveLen(1))
		Expect(wsFiltered[0].AppID).To(Equal("app-b"))

		idFiltered, err := runtimemigrate.FilterManifestEntries(
			entries,
			runtimemigrate.ScopeFilter{AppIDs: []string{"app-a"}},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(idFiltered).To(HaveLen(1))
		Expect(idFiltered[0].AppID).To(Equal("app-a"))

		_, err = runtimemigrate.FilterManifestEntries(
			entries,
			runtimemigrate.ScopeFilter{AppIDs: []string{"not-in-backup"}},
		)
		Expect(err).To(HaveOccurred())
	})
})
