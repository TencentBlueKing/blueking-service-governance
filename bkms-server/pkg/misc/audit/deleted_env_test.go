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

package audit_test

import (
	"context"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("ResolveEnvMapByNames", func() {
	var (
		ctx         context.Context
		db          *mongo.Database
		records     *audit.OperationRecordStore
		envStore    *envmodel.EnvironmentStore
		envSvc      *bkmsenv.EnvService
		workspaceID string
		standardEnv *envmodel.Environment
		featureEnv  *envmodel.Environment
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		records = testutil.NewStore(GinkgoT(), audit.OperationRecordMeta)
		envStore = testutil.NewStore(GinkgoT(), envmodel.EnvMeta)
		DeferCleanup(func() { Expect(testutil.CleanupMetaColl(audit.OperationRecordMeta)).To(Succeed()) })

		diApp := fxtest.New(GinkgoT(), bkmsenv.FxModule, fx.Populate(&envSvc))
		diApp.RequireStart()
		DeferCleanup(diApp.RequireStop)

		workspaceID = "audit-env-ws-" + stringx.Random(8)
		standardEnv = dbfactory.Env(ctx, envSvc, workspaceID)
		DeferCleanup(func() { Expect(envStore.DeleteIfExists(ctx, store.ByID(standardEnv.ID))).To(Succeed()) })
		Expect(envSvc.Update(ctx, standardEnv.ID, &envmodel.EnvironmentUpdateData{
			DisplayName: lo.ToPtr("开发环境"),
		})).To(Succeed())
		var err error
		standardEnv, err = envStore.GetByID(ctx, standardEnv.ID)
		Expect(err).NotTo(HaveOccurred())

		featureEnv = dbfactory.FeatEnv(ctx, envSvc, &bkmsapp.Application{
			ID: "owner-app", WorkspaceID: workspaceID,
		}, standardEnv)
		DeferCleanup(func() { Expect(envStore.DeleteIfExists(ctx, store.ByID(featureEnv.ID))).To(Succeed()) })
		Expect(envSvc.Update(ctx, featureEnv.ID, &envmodel.EnvironmentUpdateData{
			DisplayName: lo.ToPtr("需求联调"),
		})).To(Succeed())
		featureEnv, err = envStore.GetByID(ctx, featureEnv.ID)
		Expect(err).NotTo(HaveOccurred())
	})

	It("prefers live environments and recovers latest deleted env info from delete audit records", func() {
		// 活跃环境即使存在同名旧删除记录，也应以当前 environments 为准
		_, err := audit.AddOperationRecord(
			ctx, "alice", audit.OperationTypeDelete, audit.ResourceTypeEnv, standardEnv.ID.Hex(),
			audit.WithWorkspaceID(workspaceID),
			audit.WithEnvName(standardEnv.Name),
			audit.WithDataBefore(&envmodel.Environment{
				Name: standardEnv.Name, DisplayName: "旧开发名", Kind: envmodel.EnvironmentKindStandard,
			}),
		)
		Expect(err).NotTo(HaveOccurred())

		// 物理删除特性环境，写入两条删除记录以验证取最新一条
		Expect(envSvc.Delete(ctx, featureEnv.ID)).To(Succeed())
		olderFeat := *featureEnv
		olderFeat.DisplayName = "旧联调名"
		_, err = audit.AddOperationRecord(
			ctx, "alice", audit.OperationTypeDelete, audit.ResourceTypeEnv, featureEnv.ID.Hex(),
			audit.WithWorkspaceID(workspaceID),
			audit.WithAppID(featureEnv.OwnerAppID),
			audit.WithEnvName(featureEnv.Name),
			audit.WithDataBefore(&olderFeat),
		)
		Expect(err).NotTo(HaveOccurred())
		_, err = audit.AddOperationRecord(
			ctx, "alice", audit.OperationTypeDelete, audit.ResourceTypeEnv, featureEnv.ID.Hex(),
			audit.WithWorkspaceID(workspaceID),
			audit.WithAppID(featureEnv.OwnerAppID),
			audit.WithEnvName(featureEnv.Name),
			audit.WithDataBefore(featureEnv),
		)
		Expect(err).NotTo(HaveOccurred())

		// 非删除操作、其他资源类型及其他空间均应忽略
		_, err = audit.AddOperationRecord(
			ctx, "alice", audit.OperationTypeUpdate, audit.ResourceTypeEnv, "u1",
			audit.WithWorkspaceID(workspaceID), audit.WithEnvName("updated-only"),
			audit.WithDataBefore(&envmodel.Environment{Name: "updated-only", DisplayName: "仅更新"}),
		)
		Expect(err).NotTo(HaveOccurred())
		_, err = audit.AddOperationRecord(
			ctx, "alice", audit.OperationTypeDelete, audit.ResourceTypeApp, "a1",
			audit.WithWorkspaceID(workspaceID), audit.WithEnvName("app-del"),
			audit.WithDataBefore(&envmodel.Environment{Name: "app-del", DisplayName: "应用删除"}),
		)
		Expect(err).NotTo(HaveOccurred())
		_, err = audit.AddOperationRecord(
			ctx, "alice", audit.OperationTypeDelete, audit.ResourceTypeEnv, "o1",
			audit.WithWorkspaceID("other-ws"), audit.WithEnvName("other-ws-env"),
			audit.WithDataBefore(&envmodel.Environment{Name: "other-ws-env", DisplayName: "其他空间"}),
		)
		Expect(err).NotTo(HaveOccurred())

		envMap, err := audit.ResolveEnvMapByNames(ctx, db, workspaceID, []string{
			standardEnv.Name, featureEnv.Name, "updated-only", "app-del", "other-ws-env", "missing", "",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(envMap).To(HaveLen(2))
		Expect(envMap[standardEnv.Name].DisplayName).To(Equal("开发环境"))
		Expect(envMap[standardEnv.Name].GetKind()).To(Equal(envmodel.EnvironmentKindStandard))
		Expect(envMap[featureEnv.Name].DisplayName).To(Equal("需求联调"))
		Expect(envMap[featureEnv.Name].GetKind()).To(Equal(envmodel.EnvironmentKindFeature))
	})

	It("skips deleted env records with empty, null, or malformed data.before", func() {
		_, err := audit.AddOperationRecord(
			ctx, "alice", audit.OperationTypeDelete, audit.ResourceTypeEnv, "e1",
			audit.WithWorkspaceID(workspaceID), audit.WithEnvName("empty-before"),
		)
		Expect(err).NotTo(HaveOccurred())
		_, err = audit.AddOperationRecord(
			ctx, "alice", audit.OperationTypeDelete, audit.ResourceTypeEnv, "e2",
			audit.WithWorkspaceID(workspaceID), audit.WithEnvName("null-before"),
			audit.WithDataBefore(nil),
		)
		Expect(err).NotTo(HaveOccurred())

		now := time.Now()
		Expect(records.Create(ctx, &audit.OperationRecord{
			ID:            bson.NewObjectID(),
			Username:      "alice",
			AccessType:    audit.AccessTypeWeb,
			OperationType: audit.OperationTypeDelete,
			ResourceType:  audit.ResourceTypeEnv,
			ResourceID:    "e3",
			Result:        audit.ResultSuccess,
			Data:          audit.OperationData{Before: []byte("{invalid")},
			Group:         audit.OperationGroup{WorkspaceID: workspaceID, EnvName: "bad-json"},
			CreatedAt:     now,
			UpdatedAt:     now,
		})).To(Succeed())

		envMap, err := audit.ResolveEnvMapByNames(
			ctx, db, workspaceID, []string{"empty-before", "null-before", "bad-json"},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(envMap).To(BeEmpty())
	})
})
