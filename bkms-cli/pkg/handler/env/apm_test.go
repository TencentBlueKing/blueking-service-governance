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

package env

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("APM telemetry helpers", func() {
	Describe("IsValidApmTelemetryType", func() {
		It("accepts supported telemetry types", func() {
			for _, typ := range []string{"metric", "log", "trace", "profiling"} {
				Expect(IsValidApmTelemetryType(typ)).To(BeTrue(), typ)
			}
		})

		It("rejects unsupported telemetry types", func() {
			Expect(IsValidApmTelemetryType("")).To(BeFalse())
			Expect(IsValidApmTelemetryType("metrics")).To(BeFalse())
		})
	})

	Describe("IsApmTelemetryEnabled", func() {
		telemetry := &client.EnvApmTelemetry{
			MetricEnabled:    true,
			LogEnabled:       false,
			TraceEnabled:     true,
			ProfilingEnabled: false,
		}

		It("returns the enabled flag for the requested type", func() {
			Expect(IsApmTelemetryEnabled(telemetry, ApmTelemetryTypeMetric)).To(BeTrue())
			Expect(IsApmTelemetryEnabled(telemetry, ApmTelemetryTypeLog)).To(BeFalse())
			Expect(IsApmTelemetryEnabled(telemetry, ApmTelemetryTypeTrace)).To(BeTrue())
			Expect(IsApmTelemetryEnabled(telemetry, ApmTelemetryTypeProfiling)).To(BeFalse())
			Expect(IsApmTelemetryEnabled(telemetry, "unknown")).To(BeFalse())
		})
	})

	Describe("GetEnvApmTelemetry", func() {
		It("resolves environment and fetches telemetry", func() {
			ctx := context.Background()
			cli := mocks.NewMockClient(GinkgoT())
			cli.EXPECT().ListEnvs(ctx, "ws-1").Return([]client.Env{
				{ID: "env-1", Name: "staging"},
			}, nil)
			cli.EXPECT().GetEnvApmTelemetry(ctx, "env-1").Return(&client.EnvApmTelemetry{
				ApmID: "1001", ApmName: "staging", ProfilingEnabled: false,
				AssociatedEnvs: []client.ApmEnvInfo{{EnvID: "env-1", EnvName: "staging"}},
			}, nil)

			env, telemetry, err := GetEnvApmTelemetry(ctx, cli, "ws-1", "staging")
			Expect(err).NotTo(HaveOccurred())
			Expect(env.ID).To(Equal("env-1"))
			Expect(telemetry.ApmID).To(Equal("1001"))
		})

		It("returns error when environment is not found", func() {
			ctx := context.Background()
			cli := mocks.NewMockClient(GinkgoT())
			cli.EXPECT().ListEnvs(ctx, "ws-1").Return([]client.Env{}, nil)

			_, _, err := GetEnvApmTelemetry(ctx, cli, "ws-1", "missing")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("not found"))
		})
	})

	Describe("GetApmTelemetryByName", func() {
		It("returns telemetry status and associated environments by APM name", func() {
			ctx := context.Background()
			cli := mocks.NewMockClient(GinkgoT())
			cli.EXPECT().ListWorkspaceApms(ctx, "ws-1").Return([]client.WorkspaceApm{
				{
					ApmID: "1001", Name: "staging", MetricEnabled: true, LogEnabled: false,
					TraceEnabled: true, ProfilingEnabled: false,
					AssociatedEnvs: []client.ApmEnvInfo{{EnvID: "env-1", EnvName: "staging"}},
				},
				{ApmID: "1002", Name: "prod"},
			}, nil)

			telemetry, err := GetApmTelemetryByName(ctx, cli, "ws-1", "staging")
			Expect(err).NotTo(HaveOccurred())
			Expect(telemetry.ApmID).To(Equal("1001"))
			Expect(telemetry.ApmName).To(Equal("staging"))
			Expect(telemetry.MetricEnabled).To(BeTrue())
			Expect(telemetry.LogEnabled).To(BeFalse())
			Expect(telemetry.TraceEnabled).To(BeTrue())
			Expect(telemetry.ProfilingEnabled).To(BeFalse())
			Expect(telemetry.AssociatedEnvs).To(HaveLen(1))
		})

		It("returns error when APM name is not found", func() {
			ctx := context.Background()
			cli := mocks.NewMockClient(GinkgoT())
			cli.EXPECT().ListWorkspaceApms(ctx, "ws-1").Return([]client.WorkspaceApm{
				{ApmID: "1001", Name: "staging"},
			}, nil)

			_, err := GetApmTelemetryByName(ctx, cli, "ws-1", "missing")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("not found"))
		})
	})

	Describe("UpdateEnvApmTelemetry", func() {
		It("passes telemetry type and target state to client", func() {
			ctx := context.Background()
			cli := mocks.NewMockClient(GinkgoT())
			cli.EXPECT().UpdateEnvApmTelemetry(
				ctx, "env-1", client.UpdateEnvApmTelemetryBody{Type: "profiling", Enabled: true},
			).Return(&client.UpdateEnvApmTelemetryResult{Type: "profiling", Enabled: true, Changed: true}, nil)

			result, err := UpdateEnvApmTelemetry(ctx, cli, "env-1", "profiling", true)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changed).To(BeTrue())
		})
	})

	Describe("SharedApmEnvNames", func() {
		It("excludes current environment from shared names", func() {
			telemetry := &client.EnvApmTelemetry{
				AssociatedEnvs: []client.ApmEnvInfo{
					{EnvID: "env-1", EnvName: "staging"},
					{EnvID: "env-2", EnvName: "prod"},
				},
			}
			Expect(SharedApmEnvNames(telemetry, "staging")).To(Equal([]string{"prod"}))
		})
	})
})
