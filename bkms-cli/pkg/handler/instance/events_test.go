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

package instance

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("EventsOptions.Validate", func() {
	validOpts := func() EventsOptions {
		return EventsOptions{
			AppID:       "demo",
			EnvName:     "test",
			InstanceIDs: []string{"pod-1"},
		}
	}

	It("accepts valid options", func() {
		opts := validOpts()
		Expect(opts.Validate()).NotTo(HaveOccurred())
	})

	It("rejects missing instance IDs", func() {
		opts := validOpts()
		opts.InstanceIDs = nil
		Expect(opts.Validate()).To(HaveOccurred())
	})

	It("rejects invalid pod names", func() {
		opts := validOpts()
		opts.InstanceIDs = []string{"Pod_1"}
		Expect(opts.Validate()).To(MatchError(ContainSubstring("must be a valid pod name")))
	})

	It("rejects invalid levels", func() {
		opts := validOpts()
		opts.Level = "Error"
		Expect(opts.Validate()).To(MatchError(ContainSubstring("level must be one of")))
	})

	It("accepts Normal and Warning levels", func() {
		for _, level := range []string{"", "Normal", "Warning"} {
			opts := validOpts()
			opts.Level = level
			Expect(opts.Validate()).NotTo(HaveOccurred())
		}
	})
})

var _ = Describe("ListEvents", func() {
	const (
		appID   = "demo"
		envName = "test"
	)

	var (
		ctx context.Context
		cli *mocks.MockClient
	)

	BeforeEach(func() {
		ctx = context.Background()
		cli = mocks.NewMockClient(GinkgoT())
	})

	It("lists events across pages until exhausted", func() {
		opts := EventsOptions{InstanceIDs: []string{"pod-1"}}
		cli.EXPECT().
			ListEvents(ctx, appID, envName, client.ListEventsOptions{
				InstanceIDs: opts.InstanceIDs,
				Page:        1,
				PageSize:    client.DefaultListAppInstancesPageSize,
			}).
			Return(&client.ListEventsOutput{Events: []client.Event{{ResourcesName: "e1"}}, Total: 2}, nil)
		cli.EXPECT().
			ListEvents(ctx, appID, envName, client.ListEventsOptions{
				InstanceIDs: opts.InstanceIDs,
				Page:        2,
				PageSize:    client.DefaultListAppInstancesPageSize,
			}).
			Return(&client.ListEventsOutput{Events: []client.Event{{ResourcesName: "e2"}}, Total: 2}, nil)

		events, err := ListEvents(ctx, cli, appID, envName, opts)

		Expect(err).NotTo(HaveOccurred())
		Expect(events).To(HaveLen(2))
		Expect(events[0].ResourcesName).To(Equal("e1"))
		Expect(events[1].ResourcesName).To(Equal("e2"))
	})

	It("stops early when the limit is reached", func() {
		opts := EventsOptions{InstanceIDs: []string{"pod-1"}, Limit: 1}
		cli.EXPECT().
			ListEvents(ctx, appID, envName, client.ListEventsOptions{
				InstanceIDs: opts.InstanceIDs,
				Page:        1,
				PageSize:    client.DefaultListAppInstancesPageSize,
			}).
			Return(&client.ListEventsOutput{
				Events: []client.Event{
					{ResourcesName: "e1"},
					{ResourcesName: "e2"},
				},
				Total: 2,
			}, nil)

		events, err := ListEvents(ctx, cli, appID, envName, opts)

		Expect(err).NotTo(HaveOccurred())
		Expect(events).To(HaveLen(1))
		Expect(events[0].ResourcesName).To(Equal("e1"))
	})

	It("sorts events by creation time descending", func() {
		opts := EventsOptions{InstanceIDs: []string{"pod-1"}}
		now := time.Now()
		cli.EXPECT().
			ListEvents(ctx, appID, envName, client.ListEventsOptions{
				InstanceIDs: opts.InstanceIDs,
				Page:        1,
				PageSize:    client.DefaultListAppInstancesPageSize,
			}).
			Return(&client.ListEventsOutput{
				Events: []client.Event{
					{ResourcesName: "older", CreatedAt: now.Add(-time.Hour)},
					{ResourcesName: "newer", CreatedAt: now},
				},
				Total: 2,
			}, nil)

		events, err := ListEvents(ctx, cli, appID, envName, opts)

		Expect(err).NotTo(HaveOccurred())
		Expect(events[0].ResourcesName).To(Equal("newer"))
		Expect(events[1].ResourcesName).To(Equal("older"))
	})

	It("returns empty result when the first page is empty", func() {
		opts := EventsOptions{InstanceIDs: []string{"pod-1"}}
		cli.EXPECT().
			ListEvents(ctx, appID, envName, mock.AnythingOfType("client.ListEventsOptions")).
			Return(&client.ListEventsOutput{Total: 0}, nil)

		events, err := ListEvents(ctx, cli, appID, envName, opts)

		Expect(err).NotTo(HaveOccurred())
		Expect(events).To(BeEmpty())
	})
})

var _ = Describe("FormatAge", func() {
	It("formats sub-minute durations", func() {
		Expect(FormatAge(30 * time.Second)).To(Equal("30s"))
	})

	It("formats minutes and seconds", func() {
		Expect(FormatAge(2*time.Minute + 34*time.Second)).To(Equal("2m34s"))
		Expect(FormatAge(5 * time.Minute)).To(Equal("5m"))
	})

	It("formats hours and minutes", func() {
		Expect(FormatAge(time.Hour + 2*time.Minute)).To(Equal("1h2m"))
		Expect(FormatAge(3 * time.Hour)).To(Equal("3h"))
	})

	It("formats days and hours", func() {
		Expect(FormatAge(72*time.Hour + 4*time.Hour)).To(Equal("3d4h"))
		Expect(FormatAge(24 * time.Hour)).To(Equal("1d"))
	})

	It("clamps negative durations to zero", func() {
		Expect(FormatAge(-time.Minute)).To(Equal("0s"))
	})
})

var _ = Describe("BuildEventOutputs", func() {
	It("builds table outputs with relative age", func() {
		now := time.Now()
		events := []client.Event{{
			Level:         "Warning",
			Type:          "Unhealthy",
			ComponentName: "kubelet",
			ResourceKind:  "Pod",
			ResourcesName: "pod-1",
			Content:       "container crashed",
			CreatedAt:     now.Add(-2 * time.Minute),
		}}

		outputs := BuildEventOutputs(events, now)

		Expect(outputs).To(HaveLen(1))
		Expect(outputs[0]).To(Equal(EventOutput{
			Age:       "2m",
			Level:     "Warning",
			Type:      "Unhealthy",
			Component: "kubelet",
			Resource:  "Pod/pod-1",
			Message:   "container crashed",
		}))
	})
})
