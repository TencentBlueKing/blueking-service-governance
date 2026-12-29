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

package build

import (
	"context"
	"time"

	"github.com/bytedance/mockey"
	"github.com/hibiken/asynq"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/autodeploy"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/revision"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/taskqtask/buildpoll"
)

var _ = Describe("StartAndScheduleBuild", func() {
	masterRev := revision.CodeRevision{Type: revision.TypeBranch, Value: "master"}

	var (
		ctx          context.Context
		app          *bkmsapp.Application
		buildService *Service
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		app = &bkmsapp.Application{ID: "app-1", WorkspaceID: "ws-1"}
		buildService = &Service{}
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	It("enqueues polling with the initial interval and forwards buildConfigID", func() {
		startedAt := time.Now()
		var gotConfigID string
		mockey.Mock((*Service).Build).To(func(
			_ *Service, _ context.Context, _ *bkmsapp.Application, _ revision.CodeRevision, _, buildConfigID string,
		) (*BuildResult, error) {
			gotConfigID = buildConfigID
			return &BuildResult{
				PipelineType:    "build",
				BuildConfigName: "release",
				Record: &imagebuild.Record{
					BuildID:   "b-1",
					Status:    imagebuild.StatusRunning,
					StartedAt: startedAt,
					CreatedAt: startedAt,
				},
			}, nil
		}).Build()

		var enqueued bool
		var delay time.Duration
		mockey.Mock(taskq.Enqueue).To(func(_ context.Context, _ *taskq.Task, opts ...asynq.Option) error {
			enqueued = true
			for _, opt := range opts {
				if opt.Type() == asynq.ProcessInOpt {
					delay = opt.Value().(time.Duration)
				}
			}
			return nil
		}).Build()

		result, err := StartAndScheduleBuild(ctx, buildService, app, masterRev, "v1", StartOptions{
			BuildConfigID: "cfg-1",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Record.BuildID).To(Equal("b-1"))
		Expect(result.BuildConfigName).To(Equal("release"))
		Expect(gotConfigID).To(Equal("cfg-1"))
		Expect(enqueued).To(BeTrue())
		Expect(delay).To(Equal(10 * time.Second))
	})

	It("stores the resolved config ID even when the caller uses the default config", func() {
		db := testutil.NewDB(GinkgoT())
		id := bson.NewObjectID()
		mockey.Mock((*Service).Build).Return(&BuildResult{
			Record: &imagebuild.Record{BuildID: id.Hex(), BuildConfigID: &id, StartedAt: time.Now()},
		}, nil).Build()
		mockey.Mock(taskq.Enqueue).Return(nil).Build()

		_, err := StartAndScheduleBuild(ctx, buildService, app, masterRev, "v1", StartOptions{
			DB: db, AutoDeploy: &buildpoll.AutoDeployArgs{EnvName: "test"},
		})
		Expect(err).NotTo(HaveOccurred())
		record, err := autodeploy.GetLatest(ctx, db, app.ID, "test", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(record.BuildConfigID).To(HaveValue(Equal(id)))
	})

	It("returns error when enqueue fails", func() {
		mockey.Mock((*Service).Build).Return(&BuildResult{
			PipelineType: "build",
			Record: &imagebuild.Record{
				BuildID:   "b-1",
				Status:    imagebuild.StatusRunning,
				StartedAt: time.Now(),
			},
		}, nil).Build()
		mockey.Mock(taskq.Enqueue).Return(errors.New("redis down")).Build()

		_, err := StartAndScheduleBuild(ctx, buildService, app, masterRev, "v1", StartOptions{})
		Expect(err).To(MatchError(ContainSubstring("enqueue polling build status task")))
	})
})
