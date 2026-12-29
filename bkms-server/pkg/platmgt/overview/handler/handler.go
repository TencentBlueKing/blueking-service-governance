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

// Package handler 包含平台运营概览与集群资源使用情况 API 的 Gin Handler 实现。
package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/platmgt/overview"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/platmgt/overview/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
)

var _ overview.Handler = (*GinHandler)(nil)

// GinHandler 处理平台运营概览与集群资源使用情况 API 请求
type GinHandler struct {
	svc *overview.Service
}

// New 创建平台运营概览 Handler。
func New(registry *storereg.Registry) *GinHandler {
	return &GinHandler{svc: overview.NewService(registry.DB)}
}

// GetStatistics 获取平台基础资源数量统计
//
//	@ID			GetPlatStatistics
//	@Summary	获取平台基础资源数量统计
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Success	200	{object}	serializer.PlatStatisticsResponse
//	@Failure	400	{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/statistics [get]
func (h *GinHandler) GetStatistics(c *gin.Context) {
	result, err := h.svc.GetStatistics(c.Request.Context())
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get platform statistics"))
		return
	}
	ginutils.OK(c, serializer.PlatStatisticsResponse{
		Data: serializer.NewPlatStatisticsOutput(result),
	})
}

// ListClusterCapacities 获取所有被环境绑定的集群的资源使用情况列表
//
//	@ID			ListPlatClusterCapacities
//	@Summary	获取平台绑定集群的资源使用情况列表
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Success	200	{object}	serializer.ClusterCapacityListResponse
//	@Failure	400	{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/cluster-capacities [get]
func (h *GinHandler) ListClusterCapacities(c *gin.Context) {
	ctx := c.Request.Context()
	list, err := h.svc.ListClusterCapacities(ctx)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list platform cluster capacities"))
		return
	}
	ginutils.OK(c, serializer.NewClusterCapacityListResponse(ctx, list))
}

// GetClusterCapacity 获取平台视角下单个绑定集群的资源使用情况
//
//	@ID			GetPlatClusterCapacity
//	@Summary	获取平台单个集群的资源使用情况
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		clusterID	path		string	true	"集群 ID"
//	@Success	200			{object}	serializer.ClusterCapacityResponse
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/cluster-capacities/{clusterID} [get]
func (h *GinHandler) GetClusterCapacity(c *gin.Context) {
	var path serializer.ClusterPath
	if err := ginutils.BindURI(c, &path); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	item, err := h.svc.GetClusterCapacity(ctx, path.ClusterID)
	if err != nil {
		bkerrs.AbortWithErr(
			c,
			errors.Wrapf(err, "get platform cluster %s capacity", path.ClusterID),
			bkerrs.WhenIs(overview.ErrClusterNotFound, bkerrs.ErrCodeNotFound, i18n.Msg("cluster not found")),
		)
		return
	}
	ginutils.OK(c, serializer.ClusterCapacityResponse{
		Data: serializer.NewClusterCapacityOutput(ctx, *item),
	})
}

// ListWorkspaceResourceUsages 获取各空间的应用总数与资源申请量列表
//
//	@ID			ListPlatWorkspaceResourceUsages
//	@Summary	获取各空间的应用总数与资源申请量列表
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Success	200	{object}	serializer.WorkspaceResourceUsageListResponse
//	@Failure	400	{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/workspaces/resource-usages [get]
func (h *GinHandler) ListWorkspaceResourceUsages(c *gin.Context) {
	ctx := c.Request.Context()
	list, err := h.svc.ListWorkspaceResourceUsages(ctx)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list platform workspace resource usages"))
		return
	}
	ginutils.OK(c, serializer.NewWorkspaceResourceUsageListResponse(ctx, list))
}
