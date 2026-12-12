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

package appmodeldeploypoll

import (
	"context"
	"errors"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/hibiken/asynq"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("Enqueue", func() {
	var (
		ctx context.Context
		db  *mongo.Database
		app *bkmsapp.Application
		rec *appmodeldeploy.Record
	)

	reload := func() *appmodeldeploy.Record {
		got, err := appmodeldeploy.GetRecord(ctx, db, app.ID, rec.ID.Hex())
		Expect(err).NotTo(HaveOccurred())
		return got
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		app = &bkmsapp.Application{ID: "app-" + stringx.Random(8), WorkspaceID: "ws-1"}
		rec = newDeployingRecord(app.ID)
		Expect(store.Of(db, appmodeldeploy.RecordMeta).Create(ctx, rec)).To(Succeed())
		DeferCleanup(mockey.UnPatchAll)
	})

	It("enqueues the first polling tick of the deploy", func() {
		var got *taskq.Task
		mockey.Mock(taskq.Enqueue).To(func(_ context.Context, task *taskq.Task, _ ...asynq.Option) error {
			got = task
			return nil
		}).Build()

		Expect(Enqueue(ctx, db, app, "dev", "lane-1", rec.ID.Hex())).To(Succeed())
		Expect(got).To(Equal(Task.NewTask(Args{
			WorkspaceID: "ws-1", AppID: app.ID, EnvName: "dev", TrafficLaneName: "lane-1", DeployID: rec.ID.Hex(),
		})))
		Expect(reload().Status).To(Equal(appmodeldeploy.StatusDeploying))
	})

	It("marks the deploy record polling broken when enqueue fails", func() {
		mockey.Mock(taskq.Enqueue).Return(errors.New("redis down")).Build()

		err := Enqueue(ctx, db, app, "dev", "", rec.ID.Hex())
		Expect(err).To(MatchError(ContainSubstring("redis down")))
		got := reload()
		Expect(got.Status).To(Equal(appmodeldeploy.StatusPollingBroken))
		Expect(got.Message).To(ContainSubstring("redis down"))
		Expect(got.EndedAt.IsZero()).To(BeFalse())
	})
})
