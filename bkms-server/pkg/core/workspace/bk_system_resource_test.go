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

package workspace_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	. "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	. "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/statechange"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
)

// bkSystemResourceView 平台资源的导出字段，用于断言
type bkSystemResourceView struct {
	System        BkSystem
	ID            string
	Name          string
	Origin        BkSystemResourceOrigin
	State         BkSystemResourceState
	BlockedReason BkSystemResourceBlockedReason
}

func toBkSystemResourceView(r BkSystemResource, _ int) bkSystemResourceView {
	return bkSystemResourceView{
		System:        r.System,
		ID:            r.ID,
		Name:          r.Name,
		Origin:        r.Origin,
		State:         r.State,
		BlockedReason: r.BlockedReason,
	}
}

var _ = Describe("BK system resources", func() {
	var (
		originalCfg *config.Config
		ctx         context.Context
		code        string
		ws          *Workspace
	)

	// resourceOf 返回空间在指定平台的平台资源
	resourceOf := func(sys BkSystem) BkSystemResource {
		r, ok := lo.Find(ListBkSystemResources(ctx, ws), func(r BkSystemResource) bool { return r.System == sys })
		Expect(ok).To(BeTrue(), "workspace has no %s resource", sys)
		return r
	}

	// disable 停用指定平台的平台资源，返回启停结果
	disable := func(sys BkSystem) BkSystemResourceResult {
		return UpdateBkSystemResourcesEnabledState(ctx, []BkSystemResource{resourceOf(sys)}, false)[0]
	}

	BeforeEach(func() {
		originalCfg = config.G
		config.G = &config.Config{}
		config.G.Development.UseStubBkCI = true
		config.G.Development.UseStubBCS = true
		config.G.Development.UseStubBkMonitor = true
		ctx = auth.WithUser(context.Background(), auth.User{ID: "admin"})

		// stub 按项目 Code 全局记录启停状态，每个用例使用不同的 Code 避免相互影响
		code = fmt.Sprintf("bkms-lr-%d", time.Now().UnixNano())
		ws = &Workspace{
			ID: "demo",
			BkSystems: BkSystems{
				BkCIProjectID:      code,
				BkBCSProjectCode:   code,
				BkMonitorProjectID: "-100001",
			},
		}
	})

	AfterEach(func() {
		config.G = originalCfg
	})

	Describe("ListBkSystemResources", func() {
		It("lists bkci, bkmonitor and bcs resources in order", func() {
			resources := ListBkSystemResources(ctx, ws)

			Expect(lo.Map(resources, toBkSystemResourceView)).To(Equal([]bkSystemResourceView{
				{
					System: BkSystemBKCI, ID: code, Name: "Stub Project",
					Origin: BkSystemResourceCreated, State: BkSystemResourceReady,
				},
				{
					System: BkSystemBKMonitor, ID: "-100001", Name: "Stub 项目",
					Origin: BkSystemResourceCreated, State: BkSystemResourceReady,
				},
				{
					System: BkSystemBCS, ID: code, Name: fmt.Sprintf("Stub 项目 (%s)", code),
					Origin: BkSystemResourceCreated, State: BkSystemResourceReady, BlockedReason: BkSystemResourceUnsupported,
				},
			}))
		})

		It("marks bound resources and bkmonitor without bkms prefix as unsupported", func() {
			ws.BkSystems.IsBoundExistedBKCIProject = true
			ws.BkSystems.IsBoundExistedBCSProject = true
			ws.BkSystems.BkBCSProjectCode = "existing"

			resources := ListBkSystemResources(ctx, ws)

			Expect(lo.Map(resources, func(r BkSystemResource, _ int) BkSystemResourceOrigin { return r.Origin })).
				To(HaveEach(BkSystemResourceBound))
			Expect(resourceOf(BkSystemBKMonitor).BlockedReason).To(Equal(BkSystemResourceUnsupported))
		})

		It("takes the origin of bkmonitor from bcs when only the bcs project is bound", func() {
			ws.BkSystems.IsBoundExistedBCSProject = true

			resources := ListBkSystemResources(ctx, ws)

			Expect(lo.SliceToMap(resources, func(r BkSystemResource) (BkSystem, BkSystemResourceOrigin) {
				return r.System, r.Origin
			})).To(Equal(map[BkSystem]BkSystemResourceOrigin{
				BkSystemBKCI:      BkSystemResourceCreated,
				BkSystemBKMonitor: BkSystemResourceBound,
				BkSystemBCS:       BkSystemResourceBound,
			}))
		})

		It("skips bkmonitor before the workspace is activated", func() {
			ws.BkSystems.BkMonitorProjectID = ""

			resources := ListBkSystemResources(ctx, ws)

			Expect(lo.Map(resources, func(r BkSystemResource, _ int) BkSystem { return r.System })).
				To(Equal([]BkSystem{BkSystemBKCI, BkSystemBCS}))
		})

		It("reports missing manage permission", func() {
			mockey.PatchConvey("no manage permission", GinkgoT(), func() {
				mockey.Mock((*bkci.StubApiClient).GetProject).Return(&bkci.Project{
					Code: code, Name: "蓝盾项目", Enabled: lo.ToPtr(true),
				}, nil).Build()

				r := resourceOf(BkSystemBKCI)

				Expect(r.BlockedReason).To(Equal(BkSystemResourceNoPermission))
				Expect(r.Operable()).To(BeFalse())
			})
		})

		It("keeps bkci state unknown when bkci does not return the enabled state", func() {
			mockey.PatchConvey("no enabled field", GinkgoT(), func() {
				mockey.Mock((*bkci.StubApiClient).GetProject).Return(&bkci.Project{
					Code: code, Name: "蓝盾项目", HasManagePerm: true,
				}, nil).Build()

				r := resourceOf(BkSystemBKCI)

				Expect(r.State).To(Equal(BkSystemResourceUnknown))
				Expect(r.Operable()).To(BeTrue())
			})
		})

		It("falls back to unknown state and resource ID as name when platform queries fail", func() {
			mockey.PatchConvey("platform down", GinkgoT(), func() {
				mockey.Mock((*bkci.StubApiClient).GetProject).Return(nil, errors.New("bkci down")).Build()
				mockey.Mock((*bkmonitor.StubClient).GetMetadataSpaceDetail).
					Return(nil, errors.New("bkmonitor down")).Build()
				mockey.Mock((*bcs.StubApiClient).GetProject).Return(nil, errors.New("bcs down")).Build()

				resources := ListBkSystemResources(ctx, ws)

				Expect(lo.Map(resources, toBkSystemResourceView)).To(Equal([]bkSystemResourceView{
					{
						System: BkSystemBKCI, ID: code, Name: code,
						Origin: BkSystemResourceCreated, State: BkSystemResourceUnknown,
					},
					{
						System: BkSystemBKMonitor, ID: "-100001", Name: "-100001",
						Origin: BkSystemResourceCreated, State: BkSystemResourceUnknown,
					},
					{
						System: BkSystemBCS, ID: code, Name: code,
						Origin: BkSystemResourceCreated, State: BkSystemResourceUnknown, BlockedReason: BkSystemResourceUnsupported,
					},
				}))
			})
		})
	})

	Describe("setting enabled", func() {
		It("disables and re-enables bkci and bkmonitor resources", func() {
			targets := ListBkSystemResources(ctx, ws)[:2]

			Expect(
				UpdateBkSystemResourcesEnabledState(ctx, targets, false),
			).To(HaveEach(HaveField("Success", BeTrue())))
			Expect(resourceOf(BkSystemBKCI).State).To(Equal(BkSystemResourceDisabled))
			Expect(resourceOf(BkSystemBKMonitor).State).To(Equal(BkSystemResourceDisabled))

			Expect(
				UpdateBkSystemResourcesEnabledState(ctx, targets, true),
			).To(HaveEach(HaveField("Success", BeTrue())))
			Expect(resourceOf(BkSystemBKCI).State).To(Equal(BkSystemResourceReady))
			Expect(resourceOf(BkSystemBKMonitor).State).To(Equal(BkSystemResourceReady))
		})

		It("calls bkmonitor with the bcs project code instead of the space ID", func() {
			mockey.PatchConvey("monitor code", GinkgoT(), func() {
				var gotCode, gotStatus string
				mockey.Mock((*bkmonitor.StubClient).SetBkmsSpaceStatus).To(
					func(_ *bkmonitor.StubClient, _ context.Context, bcsProjectCode, status string) error {
						gotCode, gotStatus = bcsProjectCode, status
						return nil
					},
				).Build()

				disable(BkSystemBKMonitor)

				Expect(gotCode).To(Equal(code))
				Expect(gotStatus).To(Equal(bkmonitor.SpaceStatusDisabled))
			})
		})

		It("rejects setting bcs projects enabled", func() {
			result := disable(BkSystemBCS)

			Expect(result.Success).To(BeFalse())
			Expect(result.Reason).To(Equal(BkSystemResourceFailureUnknown))
		})

		It("keeps going and returns the platform message when one resource fails", func() {
			mockey.PatchConvey("bkci forbidden", GinkgoT(), func() {
				mockey.Mock((*bkci.StubApiClient).SetProjectEnabled).Return(&bkci.APIError{
					OpName: "v4_user_project_enable", HTTPStatus: http.StatusForbidden,
					Message: "no perm", RequestID: "req-1",
				}).Build()

				results := UpdateBkSystemResourcesEnabledState(ctx, ListBkSystemResources(ctx, ws)[:2], false)

				Expect(results[0]).To(Equal(BkSystemResourceResult{
					System: BkSystemBKCI, ID: code, Name: "Stub Project",
					Reason: BkSystemResourceFailurePermission, Detail: "no perm", RequestID: "req-1",
				}))
				Expect(results[1].Success).To(BeTrue())
			})
		})

		DescribeTable("classifies bkci errors",
			func(err error, expected BkSystemResourceFailureReason) {
				mockey.PatchConvey("bkci error", GinkgoT(), func() {
					mockey.Mock((*bkci.StubApiClient).SetProjectEnabled).Return(err).Build()
					Expect(disable(BkSystemBKCI).Reason).To(Equal(expected))
				})
			},
			Entry("forbidden", &bkci.APIError{HTTPStatus: http.StatusForbidden}, BkSystemResourceFailurePermission),
			Entry("project not exist status", &bkci.APIError{
				HTTPStatus: http.StatusOK, Status: bkci.ProjectNotExistStatus,
			}, BkSystemResourceFailureNotFound),
			Entry("service unavailable", &bkci.APIError{HTTPStatus: http.StatusServiceUnavailable},
				BkSystemResourceFailureUnavailable),
			Entry("unrecognized business error", &bkci.APIError{HTTPStatus: http.StatusOK, Status: 2100001},
				BkSystemResourceFailureUnknown),
			Entry("object not found", bkci.ObjectNotFound, BkSystemResourceFailureNotFound),
			Entry("deadline exceeded", context.DeadlineExceeded, BkSystemResourceFailureUnavailable),
			Entry("network error", &net.OpError{Op: "dial", Err: errors.New("connection refused")},
				BkSystemResourceFailureUnavailable),
			Entry("other error", errors.New("boom"), BkSystemResourceFailureUnknown),
		)

		DescribeTable("classifies bkmonitor errors",
			func(err error, expected BkSystemResourceFailureReason) {
				mockey.PatchConvey("bkmonitor error", GinkgoT(), func() {
					mockey.Mock((*bkmonitor.StubClient).SetBkmsSpaceStatus).Return(err).Build()
					Expect(disable(BkSystemBKMonitor).Reason).To(Equal(expected))
				})
			},
			Entry("not found code", &bkmonitor.APIError{HTTPStatus: http.StatusOK, Code: 404},
				BkSystemResourceFailureNotFound),
			Entry("app not authorized", &bkmonitor.APIError{HTTPStatus: http.StatusForbidden},
				BkSystemResourceFailureUnknown),
			Entry("server error", &bkmonitor.APIError{HTTPStatus: http.StatusBadGateway},
				BkSystemResourceFailureUnavailable),
			Entry("space not found", bkmonitor.ErrSpaceNotFound, BkSystemResourceFailureNotFound),
		)

		It("returns the raw bkmonitor message and request ID", func() {
			mockey.PatchConvey("bkmonitor business error", GinkgoT(), func() {
				mockey.Mock((*bkmonitor.StubClient).SetBkmsSpaceStatus).Return(&bkmonitor.APIError{
					HTTPStatus: http.StatusOK, Code: 3300001, Message: "仅支持 bkci 类型且空间 ID 以 bkms- 开头的空间",
					RequestID: "req-1",
				}).Build()

				result := disable(BkSystemBKMonitor)

				Expect(result.Detail).To(Equal("仅支持 bkci 类型且空间 ID 以 bkms- 开头的空间"))
				Expect(result.RequestID).To(Equal("req-1"))
			})
		})

		It("falls back to the full error message for non-API errors", func() {
			mockey.PatchConvey("bkci other error", GinkgoT(), func() {
				mockey.Mock((*bkci.StubApiClient).SetProjectEnabled).Return(errors.New("boom")).Build()

				result := disable(BkSystemBKCI)

				Expect(result.Detail).To(Equal(fmt.Sprintf("set bkci project %s enabled=false: boom", code)))
				Expect(result.RequestID).To(BeEmpty())
			})
		})
	})
})
