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

package rollout

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("rollout status", func() {
	progress := func() *client.BatchReleaseProgress {
		return &client.BatchReleaseProgress{
			DeployID:     "deploy-1",
			Status:       "deploying",
			StrategyID:   "strategy-1",
			StrategyName: "careful-rollout",
			Batches: []client.ReleaseStrategyBatch{
				{Target: "1", PauseMode: "permanent"},
				{Target: "25%", PauseMode: "permanent"},
				{Target: "50%", PauseMode: "permanent"},
				{Target: "100%", PauseMode: "none"},
			},
			CurrentBatchIndex:       lo.ToPtr[int64](1),
			BatchPhase:              "manual-paused",
			RolloutPhase:            "Running",
			UpdatedReplicas:         3,
			Replicas:                10,
			OldImageTag:             "v1",
			NewImageTag:             "v2",
			WorkloadUpdateRevision:  "rev-2",
			WorkloadCurrentRevision: "rev-1",
		}
	}

	It("derives state, batch states and summary", func() {
		pods := Pods{
			Updated: make([]Pod, 3),
			Pending: make([]Pod, 7),
		}

		status := buildStatus("app-1", "prod", progress(), pods, true)
		Expect(status.State).To(Equal("manual-paused"))
		Expect(status.CurrentBatchNumber).To(Equal(lo.ToPtr[int64](2)))
		Expect(status.Batches[0].State).To(Equal("completed"))
		Expect(status.Batches[1].State).To(Equal("manual-paused"))
		Expect(status.Batches[1].Current).To(BeTrue())
		Expect(status.Batches[2].State).To(Equal("pending"))
		Expect(status.Summary.UpdatedPods).To(Equal(3))
		Expect(status.Summary.PendingPods).To(Equal(7))
		Expect(status.Summary.TotalPods).To(Equal(10))
		Expect(status.Summary.CompletedBatches).To(Equal(1))
		Expect(status.Summary.TotalBatches).To(Equal(4))
	})

	It("classifies pods by workload revision and falls back to images", func() {
		p := progress()
		Expect(classifyPod(client.Instance{WorkloadRevision: "rev-2"}, p)).To(Equal(podClassUpdated))
		Expect(classifyPod(client.Instance{WorkloadRevision: "rev-1"}, p)).To(Equal(podClassPending))
		Expect(classifyPod(client.Instance{Image: "v2"}, p)).To(Equal(podClassUpdated))
		Expect(classifyPod(client.Instance{Image: "v1"}, p)).To(Equal(podClassPending))
		Expect(classifyPod(client.Instance{Image: "v0"}, p)).To(Equal(podClassUnknown))
		Expect(classifyPod(
			client.Instance{Image: "registry.example.com/ns/app:v2"}, p)).To(Equal(podClassUpdated))
		Expect(classifyPod(
			client.Instance{Image: "registry:5000/ns/app:v1"}, p)).To(Equal(podClassPending))
	})
})

var _ = Describe("operate", func() {
	ctx := context.Background()

	It("pre-reads only when a deploy ID is provided", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().OperateBatchRelease(ctx, "app-1", "prod", "", "continue").Return(nil).Once()

		Expect(operate(ctx, cli, "app-1", "prod", "", "continue")).To(Succeed())
	})

	It("refuses a mismatched deploy ID without submitting", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().GetBatchReleaseProgress(ctx, "app-1", "prod", "").
			Return(&client.BatchReleaseProgress{DeployID: "deploy-2"}, nil).Once()

		err := operate(ctx, cli, "app-1", "prod", "deploy-1", "continue")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("rollout changed"))
	})

	It("submits when the deploy ID matches", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().GetBatchReleaseProgress(ctx, "app-1", "prod", "").
			Return(&client.BatchReleaseProgress{DeployID: "deploy-1"}, nil).Once()
		cli.EXPECT().OperateBatchRelease(ctx, "app-1", "prod", "", "rollback").Return(nil).Once()

		Expect(operate(ctx, cli, "app-1", "prod", "deploy-1", "rollback")).To(Succeed())
	})

	It("reports no release when a deploy ID is provided but progress is empty", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().GetBatchReleaseProgress(ctx, "app-1", "prod", "").Return(nil, nil).Once()

		err := operate(ctx, cli, "app-1", "prod", "deploy-1", "continue")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("no rollout"))
	})
})
