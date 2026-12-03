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

package bkcibuildnodesync

import (
	"context"
	"encoding/json"
	stderrors "errors"

	"github.com/bytedance/mockey"
	"github.com/hibiken/asynq"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
)

var _ = Describe("BkCI build node sync task", func() {
	runHandler := func(ctx context.Context, args Args) error {
		payload, err := json.Marshal(args)
		Expect(err).NotTo(HaveOccurred())
		return Task.Handler()(ctx, asynq.NewTask(Task.Name(), payload))
	}

	It("stops retrying when workspaceID, database, or auth user is missing", func() {
		Expect((Args{WorkspaceID: "ws-1"}).String()).To(Equal("workspaceID=ws-1"))
		Expect(stderrors.Is(runHandler(context.Background(), Args{}), asynq.SkipRetry)).To(BeTrue())

		mockey.PatchConvey("nil registry stops retry", GinkgoT(), func() {
			mockey.Mock(storereg.G).Return((*storereg.Registry)(nil)).Build()
			err := runHandler(context.Background(), Args{WorkspaceID: "ws-1"})
			Expect(stderrors.Is(err, asynq.SkipRetry)).To(BeTrue())
		})

		mockey.PatchConvey("missing auth user stops retry", GinkgoT(), func() {
			mockey.Mock(storereg.G).Return(&storereg.Registry{DB: &mongo.Database{}}).Build()
			err := runHandler(context.Background(), Args{WorkspaceID: "ws-1"})
			Expect(stderrors.Is(err, asynq.SkipRetry)).To(BeTrue())
		})
	})

	It("forwards to PipelineManager.SyncBuildAgent and keeps transient errors retryable", func() {
		ctx := auth.WithUser(testutil.NewDefaultTenantContext(), auth.User{ID: "tester"})

		mockey.PatchConvey("forward and propagate transient error", GinkgoT(), func() {
			mockey.Mock(storereg.G).Return(&storereg.Registry{DB: &mongo.Database{}}).Build()

			var (
				syncCalls int
				syncErr   error
			)
			mockey.Mock((*bkci.PipelineManager).SyncBuildAgent).To(
				func(_ *bkci.PipelineManager, _ context.Context) error {
					syncCalls++
					return syncErr
				},
			).Build()

			Expect(runHandler(ctx, Args{WorkspaceID: "ws-1"})).To(Succeed())
			Expect(syncCalls).To(Equal(1))

			transient := stderrors.New("bkci temporary unavailable")
			syncErr = transient
			err := runHandler(ctx, Args{WorkspaceID: "ws-1"})
			Expect(err).To(MatchError(transient))
			Expect(stderrors.Is(err, asynq.SkipRetry)).To(BeFalse())
		})
	})
})
