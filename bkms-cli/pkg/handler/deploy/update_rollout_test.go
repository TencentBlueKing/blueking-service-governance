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
	"gopkg.in/yaml.v3"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("bkmsAppUpdateSpec rollout", func() {
	ctx := context.Background()

	newSpec := func() *bkmsAppUpdateSpec {
		return &bkmsAppUpdateSpec{
			UpdateMode:  fullUpdateMode,
			ImageTag:    "v2",
			Rollout:     &rolloutSpec{Strategy: "careful-rollout"},
			workspaceID: "ws-1",
		}
	}

	It("parses the rollout block from YAML", func() {
		spec := new(bkmsAppUpdateSpec)
		content := "updateMode: Config\nrollout:\n  strategy: careful-rollout\n"
		Expect(yaml.Unmarshal([]byte(content), spec)).To(Succeed())
		Expect(spec.Rollout).NotTo(BeNil())
		Expect(spec.Rollout.Strategy).To(Equal("careful-rollout"))
		Expect(spec.isRollout()).To(BeTrue())
	})

	It("validates a rollout spec", func() {
		spec := newSpec()
		spec.ImageTag = "  v2  "
		spec.Rollout.Strategy = "  careful-rollout  "
		Expect(spec.Validate()).To(Succeed())
		Expect(spec.ImageTag).To(Equal("v2"))
		Expect(spec.Rollout.Strategy).To(Equal("careful-rollout"))
	})

	It("allows a config-only rollout with updateMode Config", func() {
		spec := newSpec()
		spec.UpdateMode = configUpdateMode
		spec.ImageTag = "   "
		Expect(spec.Validate()).To(Succeed())
	})

	It("requires imageTag for Full rollout", func() {
		spec := newSpec()
		spec.ImageTag = " "
		err := spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("imageTag is empty"))
	})

	It("rejects rollout on Image mode", func() {
		spec := newSpec()
		spec.UpdateMode = imageUpdateMode
		spec.Strategy = inplaceUpdateStrategy
		err := spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("rollout is only supported"))
	})

	It("rejects a missing rollout.strategy", func() {
		spec := newSpec()
		spec.Rollout.Strategy = " "
		err := spec.Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("rollout.strategy is required"))
	})

	It("treats Full without rollout as a normal full update", func() {
		spec := newSpec()
		spec.Rollout = nil
		Expect(spec.Validate()).To(Succeed())
		Expect(spec.isRollout()).To(BeFalse())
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

	It("submits an image + config rollout with the resolved strategy", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.BKMSAppDeployRecord{{Status: "deployed", ImageTag: "v1", Replicas: 3}}, nil).Once()
		cli.EXPECT().ListRolloutStrategies(ctx, "ws-1").
			Return([]client.RolloutStrategy{{ID: "strategy-id", Name: "careful-rollout"}}, nil).Once()
		cli.EXPECT().CreateBKMSAppDeploy(ctx, "app-1", "prod", client.BKMSAppDeployOptions{
			ImageTag:          "v2",
			Replicas:          3,
			RolloutStrategyID: "strategy-id",
		}).Return(nil).Once()

		Expect(newSpec().handler(ctx, cli, "app-1", "prod")).To(Succeed())
	})

	It("submits a config-only rollout with the current image tag", func() {
		spec := newSpec()
		spec.UpdateMode = configUpdateMode
		spec.ImageTag = ""

		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.BKMSAppDeployRecord{{Status: "deployed", ImageTag: "v1", Replicas: 3}}, nil).Once()
		cli.EXPECT().ListRolloutStrategies(ctx, "ws-1").
			Return([]client.RolloutStrategy{{ID: "strategy-id", Name: "careful-rollout"}}, nil).Once()
		cli.EXPECT().CreateBKMSAppDeploy(ctx, "app-1", "prod", client.BKMSAppDeployOptions{
			ImageTag:          "v1",
			Replicas:          3,
			RolloutStrategyID: "strategy-id",
			ConfigOnly:        true,
		}).Return(nil).Once()

		Expect(spec.handler(ctx, cli, "app-1", "prod")).To(Succeed())
	})

	It("ignores imageTag for config-only rollout", func() {
		spec := newSpec()
		spec.UpdateMode = configUpdateMode
		spec.ImageTag = "v9-ignored"

		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.BKMSAppDeployRecord{{
				Status: "deployed", ImageTag: "registry.example.com:5000/team/demo:v1", Replicas: 3,
			}}, nil).Once()
		cli.EXPECT().ListRolloutStrategies(ctx, "ws-1").
			Return([]client.RolloutStrategy{{ID: "strategy-id", Name: "careful-rollout"}}, nil).Once()
		cli.EXPECT().CreateBKMSAppDeploy(ctx, "app-1", "prod", client.BKMSAppDeployOptions{
			ImageTag:          "v1",
			Replicas:          3,
			RolloutStrategyID: "strategy-id",
			ConfigOnly:        true,
		}).Return(nil).Once()

		Expect(spec.Validate()).To(Succeed())
		Expect(spec.handler(ctx, cli, "app-1", "prod")).To(Succeed())
	})

	It("requires an image tag when a config-only rollout has no current image", func() {
		spec := newSpec()
		spec.UpdateMode = configUpdateMode
		spec.ImageTag = ""

		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.BKMSAppDeployRecord{{Status: "deployed", Replicas: 3}}, nil).Once()

		err := spec.handler(ctx, cli, "app-1", "prod")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("no image tag"))
	})

	It("requires an existing deployment", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.BKMSAppDeployRecord{}, nil).Once()

		err := newSpec().handler(ctx, cli, "app-1", "prod")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("requires an existing deployment"))
	})

	It("requires a positive replica count", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListBKMSAppDeployRecords(ctx, "app-1", "prod", "", "").
			Return([]client.BKMSAppDeployRecord{{Status: "deployed", Replicas: 0}}, nil).Once()

		err := newSpec().handler(ctx, cli, "app-1", "prod")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("no instances"))
	})
})
