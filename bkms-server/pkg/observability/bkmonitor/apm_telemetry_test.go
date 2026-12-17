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

package bkmonitor_test

import (
	"context"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
	domain "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

type fakeApmTelemetryMonitorClient struct {
	*bkmapi.StubClient
	app        *bkmapi.ApmApp
	getErr     error
	startErr   error
	stopErr    error
	startCalls []*bkmapi.SwitchApmApplicationReq
	stopCalls  []*bkmapi.SwitchApmApplicationReq
}

func (c *fakeApmTelemetryMonitorClient) GetApmApp(
	_ context.Context, _, _ int64, _ string,
) (*bkmapi.ApmApp, error) {
	if c.getErr != nil {
		return nil, c.getErr
	}
	if c.app == nil {
		return nil, bkmapi.ErrApmAppNotFound
	}
	app := *c.app
	return &app, nil
}

func (c *fakeApmTelemetryMonitorClient) StartApmApplication(
	_ context.Context, req *bkmapi.SwitchApmApplicationReq,
) error {
	c.startCalls = append(c.startCalls, req)
	if c.startErr != nil {
		return c.startErr
	}
	c.setEnabled(req.Type, true)
	return nil
}

func (c *fakeApmTelemetryMonitorClient) StopApmApplication(
	_ context.Context, req *bkmapi.SwitchApmApplicationReq,
) error {
	c.stopCalls = append(c.stopCalls, req)
	if c.stopErr != nil {
		return c.stopErr
	}
	c.setEnabled(req.Type, false)
	return nil
}

func (c *fakeApmTelemetryMonitorClient) setEnabled(typ string, enabled bool) {
	if c.app == nil {
		return
	}
	switch typ {
	case "metric":
		c.app.IsEnabledMetric = enabled
	case "log":
		c.app.IsEnabledLog = enabled
	case "trace":
		c.app.IsEnabledTrace = enabled
	case "profiling":
		c.app.IsEnabledProfiling = enabled
	}
}

var _ = Describe("ApmService Telemetry", func() {
	var (
		ctx    context.Context
		diApp  *fxtest.App
		db     *mongo.Database
		apms   *domain.ApmInstConfigStore
		svc    *domain.ApmService
		envID  bson.ObjectID
		params domain.ApmTelemetryParams
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		Expect(testutil.CleanupMetaColl(domain.ApmInstConfigMeta)).To(Succeed())

		diApp = fxtest.New(
			GinkgoT(),
			domain.FxModule,
			fx.Populate(&svc),
		)
		diApp.RequireStart()

		db = testutil.NewDB(GinkgoT())
		apms = store.Of(db, domain.ApmInstConfigMeta)
		envID = bson.NewObjectID()
		params = domain.ApmTelemetryParams{Username: "tester", BkmProjectID: 2001}

		Expect(apms.Create(ctx, &domain.ApmInstConfig{
			WorkspaceID: "ws-1",
			ApmID:       1001,
			Name:        "demo",
			Token:       "token",
			AssociatedEnvs: []domain.EnvInfo{
				{EnvID: envID, EnvName: "staging"},
			},
		})).To(Succeed())
	})

	AfterEach(func() {
		diApp.RequireStop()
	})

	newRemoteApp := func() *bkmapi.ApmApp {
		return &bkmapi.ApmApp{
			ID:                 1001,
			AppName:            "demo",
			IsEnabledMetric:    true,
			IsEnabledLog:       true,
			IsEnabledTrace:     true,
			IsEnabledProfiling: false,
		}
	}

	Describe("GetTelemetry", func() {
		It("returns telemetry flags and associated environments", func() {
			client := &fakeApmTelemetryMonitorClient{StubClient: bkmapi.NewStub("tester"), app: newRemoteApp()}
			mockey.PatchConvey("get telemetry", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				telemetry, err := svc.GetTelemetry(ctx, envID, params)
				Expect(err).NotTo(HaveOccurred())
				Expect(telemetry.ApmID).To(Equal(int64(1001)))
				Expect(telemetry.ApmName).To(Equal("demo"))
				Expect(telemetry.MetricEnabled).To(BeTrue())
				Expect(telemetry.LogEnabled).To(BeTrue())
				Expect(telemetry.TraceEnabled).To(BeTrue())
				Expect(telemetry.ProfilingEnabled).To(BeFalse())
				Expect(telemetry.AssociatedEnvs).To(HaveLen(1))
				Expect(telemetry.AssociatedEnvs[0].EnvName).To(Equal("staging"))
			})
		})

		It("returns ErrApmInstConfigNotFound when environment is not bound to any APM", func() {
			_, err := svc.GetTelemetry(ctx, bson.NewObjectID(), params)
			Expect(errors.Is(err, domain.ErrApmInstConfigNotFound)).To(BeTrue())
		})

		It("propagates monitor query failure", func() {
			client := &fakeApmTelemetryMonitorClient{
				StubClient: bkmapi.NewStub("tester"),
				getErr:     errors.New("monitor unavailable"),
			}
			mockey.PatchConvey("get telemetry failure", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				_, err := svc.GetTelemetry(ctx, envID, params)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("monitor unavailable"))
			})
		})
	})

	Describe("UpdateTelemetry", func() {
		It("does not call monitor when telemetry is already in target state", func() {
			client := &fakeApmTelemetryMonitorClient{StubClient: bkmapi.NewStub("tester"), app: newRemoteApp()}
			mockey.PatchConvey("no-op update", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				telemetry, changed, err := svc.UpdateTelemetry(
					ctx, envID, domain.ApmTelemetryTypeMetric, true, params,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(changed).To(BeFalse())
				Expect(telemetry.MetricEnabled).To(BeTrue())
				Expect(client.startCalls).To(BeEmpty())
				Expect(client.stopCalls).To(BeEmpty())
			})
		})

		It("starts metric reporting via monitor start API", func() {
			client := &fakeApmTelemetryMonitorClient{StubClient: bkmapi.NewStub("tester"), app: newRemoteApp()}
			client.app.IsEnabledMetric = false
			mockey.PatchConvey("start metric", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				telemetry, changed, err := svc.UpdateTelemetry(
					ctx, envID, domain.ApmTelemetryTypeMetric, true, params,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(changed).To(BeTrue())
				Expect(telemetry.MetricEnabled).To(BeTrue())
				Expect(client.startCalls).To(HaveLen(1))
				Expect(client.stopCalls).To(BeEmpty())
				Expect(client.startCalls[0].BkBizID).To(Equal(int64(-2001)))
				Expect(client.startCalls[0].AppName).To(Equal("demo"))
				Expect(client.startCalls[0].Type).To(Equal("metric"))
			})
		})

		It("stops trace reporting via monitor stop API", func() {
			client := &fakeApmTelemetryMonitorClient{StubClient: bkmapi.NewStub("tester"), app: newRemoteApp()}
			mockey.PatchConvey("stop trace", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				telemetry, changed, err := svc.UpdateTelemetry(
					ctx, envID, domain.ApmTelemetryTypeTrace, false, params,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(changed).To(BeTrue())
				Expect(telemetry.TraceEnabled).To(BeFalse())
				Expect(client.stopCalls).To(HaveLen(1))
				Expect(client.stopCalls[0].Type).To(Equal("trace"))
				Expect(client.startCalls).To(BeEmpty())
			})
		})

		It("keeps original state and returns rejection reason when monitor rejects", func() {
			client := &fakeApmTelemetryMonitorClient{
				StubClient: bkmapi.NewStub("tester"),
				app:        newRemoteApp(),
				startErr: &bkmapi.ApmSwitchRejectedError{
					Type:    "profiling",
					Enabled: true,
					Reason:  "profiling is not allowed",
				},
			}
			mockey.PatchConvey("rejected start", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				_, changed, err := svc.UpdateTelemetry(
					ctx, envID, domain.ApmTelemetryTypeProfiling, true, params,
				)
				Expect(err).To(HaveOccurred())
				Expect(changed).To(BeFalse())
				var rejected *bkmapi.ApmSwitchRejectedError
				Expect(errors.As(err, &rejected)).To(BeTrue())
				Expect(rejected.Reason).To(Equal("profiling is not allowed"))

				// 重新查询时仍为原状态
				telemetry, getErr := svc.GetTelemetry(ctx, envID, params)
				Expect(getErr).NotTo(HaveOccurred())
				Expect(telemetry.ProfilingEnabled).To(BeFalse())
			})
		})
	})
})
