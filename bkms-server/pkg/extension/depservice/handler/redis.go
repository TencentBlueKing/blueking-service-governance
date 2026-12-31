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

// Package handler contains Gin handlers for dependency service APIs.
package handler

import (
	"context"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkcc"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const redisPlanName = "default"

// Handler handles Gin dependency service API requests.
type Handler struct {
	registry *storereg.Registry
}

// New creates a Handler.
func New(registry *storereg.Registry) *Handler {
	return &Handler{registry: registry}
}

func (h *Handler) serviceManager() *depservice.ServiceManager {
	return depservice.New(h.registry.DB)
}

// CreateRedisInstance 申请创建 Redis 依赖服务实例。
//
//	@ID			CreateRedisInstance
//	@Summary	创建 Redis 依赖服务实例
//	@Description	使用工作空间绑定的业务申请 Redis，后端根据业务 ID 从蓝鲸 CMDB 获取 DBM 业务代号。
//	@Tags		depservice-redis
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string								true	"工作空间 ID"
//	@Param		body		body		serializer.CreateRedisInstanceInput	true	"请求体"
//	@Success	201			{object}	serializer.CreateRedisInstanceOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/deps/redis [post]
func (h *Handler) CreateRedisInstance(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var jsonInput serializer.CreateRedisInstanceInput
	if err := ginutils.BindURIJSON(c, &uriInput, &jsonInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := perm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	bkBizID, err := strconv.Atoi(ws.BkSystems.BkCCBizID)
	if err != nil || bkBizID <= 0 {
		bkerrs.AbortWithErr(
			c,
			bkerrs.New(bkerrs.ErrCodeInvalidRequest, i18n.Msg("workspace is not bound to a business")),
		)
		return
	}

	user := auth.MustGetUser(ctx)
	client, err := bkcc.New(user)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "create CMDB client"))
		return
	}
	biz, err := client.GetBusinessByID(ctx, int64(bkBizID))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(err, "get business %d from CMDB", bkBizID))
		return
	}
	dbAppAbbr := strings.TrimSpace(biz.DBAppAbbr)
	if dbAppAbbr == "" {
		bkerrs.AbortWithErr(c, bkerrs.New(
			bkerrs.ErrCodeInvalidRequest, i18n.Msg("CMDB did not return the DBM business code"),
		))
		return
	}

	createParams := jsonInput.ToCreateParams(bkBizID, dbAppAbbr)
	if err = createParams.Validate(); err != nil {
		bkerrs.AbortInvalidRequest(c, err, i18n.Msg("Redis instance configuration is invalid"))
		return
	}

	instID, err := h.serviceManager().CreateServiceInstance(ctx, &depservice.CreateServiceInstanceParams{
		Name:        jsonInput.Name,
		ServiceName: provider.ServiceNameRedis,
		PlanName:    redisPlanName,
		ScopeType:   model.ScopeType(jsonInput.ScopeType),
		ScopeValues: jsonInput.ScopeValues,
		WorkspaceID: ws.ID,
		Description: jsonInput.Description,
		Operator:    user.ID,
		Params:      createParams,
	})
	if err != nil {
		bkerrs.AbortWithErr(c, mapManagerErr(err, "create redis instance"))
		return
	}

	ginutils.Created(c, serializer.CreateRedisInstanceOutput{
		Data: serializer.CreateRedisInstanceOutputObj{
			ID:     instID.Hex(),
			Status: string(model.ProvisioningStatus),
		},
	})
}

// ListRedisInstances 查询 workspace 下 Redis 实例列表。
//
//	@ID			ListRedisInstances
//	@Summary	查询 Redis 依赖服务实例列表
//	@Tags		depservice-redis
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Param		status		query		string	false	"实例状态"
//	@Param		scopeType	query		string	false	"作用域类型"
//	@Success	200			{object}	serializer.ListRedisInstancesOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/deps/redis [get]
func (h *Handler) ListRedisInstances(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var queryInput serializer.ListRedisInstancesQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, perm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	mgr := h.serviceManager()
	insts, err := mgr.ListServiceInstances(ctx, &depservice.ListServiceInstancesParams{
		WorkspaceID: uriInput.WorkspaceID,
		ServiceName: provider.ServiceNameRedis,
		Status:      model.InstanceStatus(queryInput.Status),
		ScopeType:   model.ScopeType(queryInput.ScopeType),
	})
	if err != nil {
		bkerrs.AbortWithErr(c, mapManagerErr(err, "list redis instances"))
		return
	}

	usedApps, err := h.usedAppIDsByInstance(ctx, &model.BindingQueryOptions{
		WorkspaceID: uriInput.WorkspaceID,
		ServiceName: provider.ServiceNameRedis,
	})
	if err != nil {
		bkerrs.AbortWithErr(c, mapManagerErr(err, "list redis bindings"))
		return
	}

	ginutils.OK(c, serializer.ListRedisInstancesOutput{
		Data: lo.Map(insts, func(inst *model.ServiceInstance, _ int) *serializer.RedisInstanceOutputObj {
			return new(serializer.RedisInstanceOutputObj).FromModel(inst).WithUsedAppIDs(usedApps[inst.ID])
		}),
	})
}

// GetRedisInstance 查询 Redis 实例详情。
//
//	@ID			GetRedisInstance
//	@Summary	查询 Redis 依赖服务实例详情
//	@Tags		depservice-redis
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Param		instanceID	path		string	true	"实例 ID"
//	@Success	200			{object}	serializer.GetRedisInstanceOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/deps/redis/{instanceID} [get]
func (h *Handler) GetRedisInstance(c *gin.Context) {
	var uriInput serializer.WorkspaceInstanceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, perm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	inst, err := h.loadRedisInstance(ctx, uriInput.WorkspaceID, uriInput.InstanceID)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	usedApps, err := h.usedAppIDsByInstance(ctx, &model.BindingQueryOptions{InstanceID: inst.ID})
	if err != nil {
		bkerrs.AbortWithErr(c, mapManagerErr(err, "list redis bindings"))
		return
	}

	ginutils.OK(c, serializer.GetRedisInstanceOutput{
		Data: new(serializer.RedisInstanceOutputObj).FromModel(inst).WithUsedAppIDs(usedApps[inst.ID]),
	})
}

// DeleteRedisInstance 删除 Redis 实例。
//
//	@ID			DeleteRedisInstance
//	@Summary	删除 Redis 依赖服务实例
//	@Tags		depservice-redis
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Param		instanceID	path		string	true	"实例 ID"
//	@Success	200			{object}	serializer.EmptyOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/deps/redis/{instanceID} [delete]
func (h *Handler) DeleteRedisInstance(c *gin.Context) {
	var uriInput serializer.WorkspaceInstanceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, perm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	inst, err := h.loadRedisInstance(ctx, uriInput.WorkspaceID, uriInput.InstanceID)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = h.serviceManager().DeleteServiceInstance(ctx, inst.ID); err != nil {
		bkerrs.AbortWithErr(c, mapManagerErr(err, "delete redis instance"))
		return
	}

	ginutils.OK(c, serializer.EmptyOutput{})
}

func (h *Handler) loadRedisInstance(
	ctx context.Context,
	workspaceID, instanceID string,
) (*model.ServiceInstance, error) {
	objID, err := bson.ObjectIDFromHex(instanceID)
	if err != nil {
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidRequest, i18n.Msg("invalid Redis instance ID"))
	}

	inst, err := h.serviceManager().GetServiceInstance(ctx, objID)
	if err != nil {
		return nil, mapManagerErr(err, "get redis instance")
	}
	if inst.WorkspaceID != workspaceID || inst.ServiceName != provider.ServiceNameRedis {
		return nil, bkerrs.Errorf(
			bkerrs.ErrCodeNotFound, i18n.Msg("Redis instance %s not found"), instanceID,
		)
	}
	return inst, nil
}

func (h *Handler) usedAppIDsByInstance(
	ctx context.Context,
	opts *model.BindingQueryOptions,
) (map[bson.ObjectID][]string, error) {
	bindings, err := store.Of(h.registry.DB, model.ServiceBindingMeta).List(ctx, model.ByBindingQuery(opts))
	if err != nil {
		return nil, errors.Wrap(err, "list service bindings")
	}

	result := make(map[bson.ObjectID][]string)
	for _, binding := range bindings {
		for _, instID := range binding.InstanceIDs {
			if !lo.Contains(result[instID], binding.AppID) {
				result[instID] = append(result[instID], binding.AppID)
			}
		}
	}
	return result, nil
}

func mapManagerErr(err error, message string) error {
	if err == nil {
		return nil
	}
	return bkerrs.Match(bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, message), managerErrRules)
}

var managerErrRules = bkerrs.Rules(
	bkerrs.WhenIs(
		model.ErrInvalidScope,
		bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("Redis instance scope is invalid"),
	),
	func(err error) *bkerrs.Error {
		if !model.AsNotFoundError(err) {
			return nil
		}
		return bkerrs.Wrap(err, bkerrs.ErrCodeNotFound, i18n.Msg("dependency service resource not found"))
	},
	bkerrs.WhenIs(
		model.ErrBindingNameExists,
		bkerrs.ErrCodeAlreadyExists,
		i18n.Msg("service binding name already exists"),
	),
	bkerrs.WhenIs(
		model.ErrInstanceNameExists,
		bkerrs.ErrCodeAlreadyExists,
		i18n.Msg("service instance name already exists"),
	),
	bkerrs.WhenIs(
		depservice.ErrInvalidArgument,
		bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("invalid dependency service request"),
	),
)
