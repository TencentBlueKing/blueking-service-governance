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

package gpa

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("Get", func() {
	const (
		appID   = "demo"
		envName = "prod"
	)

	var (
		ctx context.Context
		cli *mocks.MockClient
	)

	BeforeEach(func() {
		ctx = context.Background()
		cli = mocks.NewMockClient(GinkgoT())
	})

	It("returns the gpa config", func() {
		cli.EXPECT().
			GetAppEnvGPAConfig(mock.Anything, appID, envName).
			Return(&client.GPAConfig{Name: "gpa-abc", MinReplicas: 1, MaxReplicas: 3}, nil)

		cfg, err := Get(ctx, cli, appID, envName)

		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.Name).To(Equal("gpa-abc"))
	})

	It("returns nil without error when not configured", func() {
		cli.EXPECT().
			GetAppEnvGPAConfig(mock.Anything, appID, envName).
			Return(nil, client.ErrGPAConfigNotFound)
		cli.EXPECT().
			ListAppEnvs(mock.Anything, appID).
			Return([]client.Env{{Name: "stag"}, {Name: envName}}, nil)

		cfg, err := Get(ctx, cli, appID, envName)

		Expect(err).NotTo(HaveOccurred())
		Expect(cfg).To(BeNil())
	})

	It("reports a missing environment instead of not configured", func() {
		cli.EXPECT().
			GetAppEnvGPAConfig(mock.Anything, appID, envName).
			Return(nil, client.ErrGPAConfigNotFound)
		cli.EXPECT().
			ListAppEnvs(mock.Anything, appID).
			Return([]client.Env{{Name: "stag"}}, nil)

		cfg, err := Get(ctx, cli, appID, envName)

		Expect(err).To(MatchError(`environment "prod" not found for app "demo"`))
		Expect(cfg).To(BeNil())
	})

	It("returns the error when checking the environment fails", func() {
		cli.EXPECT().
			GetAppEnvGPAConfig(mock.Anything, appID, envName).
			Return(nil, client.ErrGPAConfigNotFound)
		cli.EXPECT().
			ListAppEnvs(mock.Anything, appID).
			Return(nil, errors.New("boom"))

		cfg, err := Get(ctx, cli, appID, envName)

		Expect(err).To(MatchError("check environment: boom"))
		Expect(cfg).To(BeNil())
	})

	It("passes through other errors", func() {
		cli.EXPECT().
			GetAppEnvGPAConfig(mock.Anything, appID, envName).
			Return(nil, errors.New("boom"))

		cfg, err := Get(ctx, cli, appID, envName)

		Expect(err).To(MatchError("boom"))
		Expect(cfg).To(BeNil())
	})
})

var _ = Describe("ToTableRow", func() {
	It("flattens config and status", func() {
		row := ToTableRow(&client.GPAConfig{
			Name:            "gpa-abc",
			Enabled:         true,
			MinReplicas:     2,
			MaxReplicas:     10,
			ComputeByLimits: true,
			Metrics: []client.GPAMetric{
				{Resource: "cpu", AverageUtilization: 70},
				{Resource: "memory", AverageUtilization: 80},
			},
			TimeRanges: []client.GPATimeRange{
				{Schedule: "0 9 * * 1-5", DesiredReplicas: 5, Enabled: true},
				{Schedule: "0 1,13 * * *", DesiredReplicas: 2, Enabled: false},
			},
			Status: &client.GPAStatus{
				CurrentReplicas: 3,
				DesiredReplicas: 4,
				LastScaleTime:   "2026-12-24T10:00:00Z",
				Phase:           "Active",
			},
		})

		Expect(row).To(Equal(ConfigTableRow{
			Name:            "gpa-abc",
			Enabled:         true,
			MinReplicas:     2,
			MaxReplicas:     10,
			ComputeByLimits: true,
			Phase:           "Active",
			CurrentReplicas: "3",
			DesiredReplicas: "4",
			LastScaleTime:   "2026-12-24T10:00:00Z",
			Metrics:         "cpu:70%, memory:80%",
			TimeRanges:      "0 9 * * 1-5 => 5; 0 1,13 * * * => 2 (disabled)",
		}))
	})

	It("leaves runtime fields empty when status is nil", func() {
		row := ToTableRow(&client.GPAConfig{Name: "gpa-abc", MinReplicas: 1, MaxReplicas: 2})

		Expect(row.Phase).To(BeEmpty())
		Expect(row.CurrentReplicas).To(BeEmpty())
		Expect(row.DesiredReplicas).To(BeEmpty())
		Expect(row.LastScaleTime).To(BeEmpty())
		Expect(row.Metrics).To(BeEmpty())
		Expect(row.TimeRanges).To(BeEmpty())
	})
})
