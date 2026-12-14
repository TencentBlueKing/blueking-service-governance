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

package deploy

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("appModelUpdateSpec batch release", func() {
	ctx := context.Background()

	newSpec := func() *appModelUpdateSpec {
		return &appModelUpdateSpec{
			UpdateMode:   fullUpdateMode,
			ImageTag:     "v2",
			BatchRelease: &batchReleaseSpec{Strategy: "careful-rollout"},
			workspaceID:  "ws-1",
		}
	}

	It("validates a batch release spec", func() {
		spec := newSpec()
		spec.ImageTag = "  v2  "
		spec.BatchRelease.Strategy = "  careful-rollout  "
		Expect(spec.Validate()).To(Succeed())
		Expect(spec.ImageTag).To(Equal("v2"))
		Expect(spec.BatchRelease.Strategy).To(Equal("careful-rollout"))
	})

	It("allows a config-only release with updateMode Config", func() {
		spec := newSpec()
		spec.UpdateMode = configUpdateMode
		spec.ImageTag = "   "
		Expect(spec.Validate()).To(Succeed())
	})

	It("requires imageTag for Full batch release", func() {
		spec := newSpec()
		spec.ImageTag = " "
		err := spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("imageTag is empty"))
	})

	It("rejects batchRelease on Image mode", func() {
		spec := newSpec()
		spec.UpdateMode = imageUpdateMode
		spec.Strategy = inplaceUpdateStrategy
		err := spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("batchRelease is only supported"))
	})

	It("rejects a missing batchRelease.strategy", func() {
		spec := newSpec()
		spec.BatchRelease.Strategy = " "
		err := spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("batchRelease.strategy is required"))
	})

	It("rejects legacy strategyID and releaseStrategy fields", func() {
		spec := newSpec()
		spec.StrategyID = "legacy"
		err := spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("strategyID is no longer supported"))

		spec = newSpec()
		spec.ReleaseStrategy = "legacy"
		err = spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("releaseStrategy is no longer supported"))
	})

	It("treats Full without batchRelease as a normal full update", func() {
		spec := newSpec()
		spec.BatchRelease = nil
		Expect(spec.Validate()).To(Succeed())
		Expect(spec.isBatchRelease()).To(BeFalse())
	})

	It("rejects replicas", func() {
		spec := newSpec()
		spec.Replicas = lo.ToPtr[uint32](3)
		err := spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("replicas is not supported"))
	})

	It("rejects strategy and instanceIDs", func() {
		spec := newSpec()
		spec.Strategy = inplaceUpdateStrategy
		Expect(spec.Validate()).To(HaveOccurred())

		spec = newSpec()
		spec.InstanceIDs = "pod-1;pod-2"
		Expect(spec.Validate()).To(HaveOccurred())
	})

	It("submits an image + config batch release with the resolved strategy", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.AppModelDeployRecord{{Status: "deployed", ImageTag: "v1", Replicas: 3}}, nil).Once()
		cli.EXPECT().ListReleaseStrategies(ctx, "ws-1").
			Return([]client.ReleaseStrategy{{ID: "strategy-id", Name: "careful-rollout"}}, nil).Once()
		cli.EXPECT().CreateBKMSAppDeploy(ctx, "app-1", "prod", client.AppModelDeployOptions{
			ImageTag:          "v2",
			Replicas:          3,
			ReleaseStrategyID: "strategy-id",
		}).Return(nil).Once()

		Expect(newSpec().handler(ctx, cli, "app-1", "prod")).To(Succeed())
	})

	It("submits a config-only batch release with the current image tag", func() {
		spec := newSpec()
		spec.UpdateMode = configUpdateMode
		spec.ImageTag = ""

		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.AppModelDeployRecord{{Status: "deployed", ImageTag: "v1", Replicas: 3}}, nil).Once()
		cli.EXPECT().ListReleaseStrategies(ctx, "ws-1").
			Return([]client.ReleaseStrategy{{ID: "strategy-id", Name: "careful-rollout"}}, nil).Once()
		cli.EXPECT().CreateBKMSAppDeploy(ctx, "app-1", "prod", client.AppModelDeployOptions{
			ImageTag:          "v1",
			Replicas:          3,
			ReleaseStrategyID: "strategy-id",
		}).Return(nil).Once()

		Expect(spec.handler(ctx, cli, "app-1", "prod")).To(Succeed())
	})

	It("ignores imageTag for config-only batch release", func() {
		spec := newSpec()
		spec.UpdateMode = configUpdateMode
		spec.ImageTag = "v9-ignored"

		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.AppModelDeployRecord{{Status: "deployed", ImageTag: "v1", Replicas: 3}}, nil).Once()
		cli.EXPECT().ListReleaseStrategies(ctx, "ws-1").
			Return([]client.ReleaseStrategy{{ID: "strategy-id", Name: "careful-rollout"}}, nil).Once()
		cli.EXPECT().CreateBKMSAppDeploy(ctx, "app-1", "prod", client.AppModelDeployOptions{
			ImageTag:          "v1",
			Replicas:          3,
			ReleaseStrategyID: "strategy-id",
		}).Return(nil).Once()

		Expect(spec.Validate()).To(Succeed())
		Expect(spec.handler(ctx, cli, "app-1", "prod")).To(Succeed())
	})

	It("requires an image tag when a config-only release has no current image", func() {
		spec := newSpec()
		spec.UpdateMode = configUpdateMode
		spec.ImageTag = ""

		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.AppModelDeployRecord{{Status: "deployed", Replicas: 3}}, nil).Once()

		err := spec.handler(ctx, cli, "app-1", "prod")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("no image tag"))
	})

	It("requires an existing deployment", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.AppModelDeployRecord{}, nil).Once()

		err := newSpec().handler(ctx, cli, "app-1", "prod")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("requires an existing deployment"))
	})

	It("requires a positive replica count", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.AppModelDeployRecord{{Status: "deployed", Replicas: 0}}, nil).Once()

		err := newSpec().handler(ctx, cli, "app-1", "prod")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("no instances"))
	})
})

var _ = Describe("batch release status", func() {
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

	It("derives state, batch states, actions and summary", func() {
		pods := BatchReleasePods{
			Updated: make([]BatchReleasePod, 3),
			Pending: make([]BatchReleasePod, 7),
		}

		status := buildBatchReleaseStatus("app-1", "prod", progress(), pods, true)
		Expect(status.State).To(Equal("manual-paused"))
		Expect(status.CurrentBatchNumber).To(Equal(lo.ToPtr[int64](2)))
		Expect(status.Batches[0].State).To(Equal("completed"))
		Expect(status.Batches[1].State).To(Equal("manual-paused"))
		Expect(status.Batches[1].Current).To(BeTrue())
		Expect(status.Batches[2].State).To(Equal("pending"))
		Expect(status.Actions).To(ContainElements("continue", "skip", "rollback"))
		Expect(status.Summary.UpdatedPods).To(Equal(3))
		Expect(status.Summary.PendingPods).To(Equal(7))
		Expect(status.Summary.TotalPods).To(Equal(10))
		Expect(status.Summary.CompletedBatches).To(Equal(1))
		Expect(status.Summary.TotalBatches).To(Equal(4))
	})

	It("offers pause while a pending batch is running", func() {
		p := progress()
		p.CurrentBatchIndex = lo.ToPtr[int64](0)
		p.BatchPhase = "pending"

		actions := batchReleaseActions(p)
		Expect(actions).To(ContainElements("pause", "skip", "rollback"))
	})

	It("classifies pods by workload revision and falls back to images", func() {
		p := progress()
		Expect(classifyBatchReleasePod(client.Instance{WorkloadRevision: "rev-2"}, p)).To(Equal(podClassUpdated))
		Expect(classifyBatchReleasePod(client.Instance{WorkloadRevision: "rev-1"}, p)).To(Equal(podClassPending))
		Expect(classifyBatchReleasePod(client.Instance{Image: "v2"}, p)).To(Equal(podClassUpdated))
		Expect(classifyBatchReleasePod(client.Instance{Image: "v1"}, p)).To(Equal(podClassPending))
		Expect(classifyBatchReleasePod(client.Instance{Image: "v0"}, p)).To(Equal(podClassUnknown))
	})
})

var _ = Describe("operateBatchRelease", func() {
	ctx := context.Background()

	It("pre-reads only when a deploy ID is provided", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().OperateBatchRelease(ctx, "app-1", "prod", "", "continue").Return(nil).Once()

		Expect(operateBatchRelease(ctx, cli, "app-1", "prod", "", "continue")).To(Succeed())
	})

	It("refuses a mismatched deploy ID without submitting", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().GetBatchReleaseProgress(ctx, "app-1", "prod", "").
			Return(&client.BatchReleaseProgress{DeployID: "deploy-2"}, nil).Once()

		err := operateBatchRelease(ctx, cli, "app-1", "prod", "deploy-1", "continue")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("release changed"))
	})

	It("submits when the deploy ID matches", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().GetBatchReleaseProgress(ctx, "app-1", "prod", "").
			Return(&client.BatchReleaseProgress{DeployID: "deploy-1"}, nil).Once()
		cli.EXPECT().OperateBatchRelease(ctx, "app-1", "prod", "", "rollback").Return(nil).Once()

		Expect(operateBatchRelease(ctx, cli, "app-1", "prod", "deploy-1", "rollback")).To(Succeed())
	})

	It("reports no release when a deploy ID is provided but progress is empty", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().GetBatchReleaseProgress(ctx, "app-1", "prod", "").Return(nil, nil).Once()

		err := operateBatchRelease(ctx, cli, "app-1", "prod", "deploy-1", "continue")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("no batch release"))
	})
})
