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

package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
)

// 占位声明，用于让 swag 能在本文件解析 swagger 注释中引用的 serializer 类型
var _ = serializer.EmptyOutput{}

// taf-deploys 路由作为 bkmsapp-deploys 的历史兼容入口：
// 同时接受旧 type=taf 与已迁移的 type=bkmsApp（framework=taf）应用，并在响应头及日志/指标记录废弃观测。

// ListTafDeployRecords 获取 TAF 应用部署记录列表
//
//	@ID				ListTafDeployRecords
//	@Summary		获取 TAF 应用部署记录列表
//	@Description	已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys
//	@Deprecated
//	@Tags			deploy
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID			path		string	true	"应用 ID"
//	@Param			envName			path		string	true	"部署环境名称"
//	@Param			trafficLaneName	query		string	false	"部署的泳道名称（空字符串表示不使用泳道）"
//	@Param			keyword			query		string	false	"搜索关键字"
//	@Param			page			query		int		true	"分页页码（从 1 开始）"
//	@Param			pageSize		query		int		true	"分页大小"
//	@Success		200				{object}	serializer.ListAppModelDeployRecordsOutput
//	@Failure		400				{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs/{envName}/taf-deploys [get]
func (h *Handler) ListTafDeployRecords(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(
		c, "GET /apps/:appID/envs/:envName/taf-deploys", "/apps/:appID/envs/:envName/bkmsapp-deploys",
	)
	defer obs.Finish()
	h.listAppModelDeployRecords(c, appruntime.FrameworkTAF, obs)
}

// PreCheckTafDeploy checks a TAF deployment before create.
//
//	@ID				PreCheckTafDeploy
//	@Summary		TAF 部署前检查
//	@Description	已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/precheck
//	@Deprecated
//	@Tags			deploy
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Param			envName	path		string	true	"部署环境名称"
//	@Success		200		{object}	serializer.DeployPreCheckOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs/{envName}/taf-deploys/precheck [get]
func (h *Handler) PreCheckTafDeploy(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(
		c,
		"GET /apps/:appID/envs/:envName/taf-deploys/precheck",
		"/apps/:appID/envs/:envName/bkmsapp-deploys/precheck",
	)
	defer obs.Finish()
	h.preCheckDeploy(c, appruntime.FrameworkTAF, obs)
}

// CreateTafDeploy 创建 TAF 应用部署
//
//	@ID				CreateTafDeploy
//	@Summary		创建 TAF 应用部署
//	@Description	已废弃，请改用 POST /apps/{appID}/envs/{envName}/bkmsapp-deploys
//	@Deprecated
//	@Tags			deploy
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string									true	"应用 ID"
//	@Param			envName	path		string									true	"部署环境名称"
//	@Param			body	body		serializer.CreateAppModelDeployInput	true	"创建 TAF 部署请求"
//	@Success		200		{object}	serializer.EmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs/{envName}/taf-deploys [post]
func (h *Handler) CreateTafDeploy(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(
		c, "POST /apps/:appID/envs/:envName/taf-deploys", "/apps/:appID/envs/:envName/bkmsapp-deploys",
	)
	defer obs.Finish()
	h.createAppModelDeploy(c, appruntime.FrameworkTAF, obs)
}

// DeleteTafDeploy 删除 TAF 应用部署（下架当前环境最新版本）
//
//	@ID				DeleteTafDeploy
//	@Summary		删除 TAF 应用部署（下架当前环境最新版本）
//	@Description	已废弃，请改用 DELETE /apps/{appID}/envs/{envName}/bkmsapp-deploys
//	@Deprecated
//	@Tags			deploy
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID			path		string	true	"应用 ID"
//	@Param			envName			path		string	true	"部署环境名称"
//	@Param			trafficLaneName	query		string	false	"部署的泳道名称（空字符串表示不使用泳道）"
//	@Success		200				{object}	serializer.EmptyOutput
//	@Failure		400				{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs/{envName}/taf-deploys [delete]
func (h *Handler) DeleteTafDeploy(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(
		c, "DELETE /apps/:appID/envs/:envName/taf-deploys", "/apps/:appID/envs/:envName/bkmsapp-deploys",
	)
	defer obs.Finish()
	h.deleteAppModelDeploy(c, appruntime.FrameworkTAF, obs)
}

// ListTafResourceSnapshots 获取 TAF 应用资源快照列表
//
//	@ID				ListTafResourceSnapshots
//	@Summary		获取 TAF 应用资源快照列表
//	@Description	已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/{deployID}/resource-snapshots
//	@Deprecated
//	@Tags			deploy
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string	true	"应用 ID"
//	@Param			envName		path		string	true	"部署环境名称"
//	@Param			deployID	path		string	true	"部署记录 ID"
//	@Param			page		query		int		true	"分页页码（从 1 开始）"
//	@Param			pageSize	query		int		true	"分页大小"
//	@Success		200			{object}	serializer.ListAppModelResourceSnapshotsOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs/{envName}/taf-deploys/{deployID}/resource-snapshots [get]
func (h *Handler) ListTafResourceSnapshots(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(
		c,
		"GET /apps/:appID/envs/:envName/taf-deploys/:deployID/resource-snapshots",
		"/apps/:appID/envs/:envName/bkmsapp-deploys/:deployID/resource-snapshots",
	)
	defer obs.Finish()
	h.listAppModelResourceSnapshots(c, appruntime.FrameworkTAF, obs)
}

// GetTafResourceSnapshot 获取 TAF 类型应用部署记录下某个资源的快照详情（具体 k8s 资源的 Manifest 等）
//
//	@ID				GetTafResourceSnapshot
//	@Summary		获取 TAF 类型应用部署记录下某个资源的快照详情（具体 k8s 资源的 Manifest 等）
//	@Description	已废弃，请改用 bkmsapp-deploys 对应路径的资源快照详情接口
//	@Deprecated
//	@Tags			deploy
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string	true	"应用 ID"
//	@Param			envName		path		string	true	"部署环境名称"
//	@Param			deployID	path		string	true	"部署记录 ID"
//	@Param			snapshotID	path		string	true	"资源清单快照 ID"
//	@Success		200			{object}	serializer.GetAppModelResourceSnapshotOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs/{envName}/taf-deploys/{deployID}/resource-snapshots/{snapshotID} [get]
func (h *Handler) GetTafResourceSnapshot(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(
		c,
		"GET /apps/:appID/envs/:envName/taf-deploys/:deployID/resource-snapshots/:snapshotID",
		"/apps/:appID/envs/:envName/bkmsapp-deploys/:deployID/resource-snapshots/:snapshotID",
	)
	defer obs.Finish()
	h.getAppModelResourceSnapshot(c, appruntime.FrameworkTAF, obs)
}

// GetLatestTafDeployStatus 获取 TAF 应用最新一次部署的状态
//
//	@ID				GetLatestTafDeployStatus
//	@Summary		获取 TAF 应用最新一次部署的状态
//	@Description	已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/latest-status
//	@Deprecated
//	@Tags			deploy
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID			path		string	true	"应用 ID"
//	@Param			envName			path		string	true	"部署环境名称"
//	@Param			trafficLaneName	query		string	false	"部署的泳道名称（空字符串表示不使用泳道）"
//	@Success		200				{object}	serializer.GetLatestAppModelDeployStatusOutput
//	@Failure		400				{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs/{envName}/taf-deploys/latest-status [get]
func (h *Handler) GetLatestTafDeployStatus(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(
		c,
		"GET /apps/:appID/envs/:envName/taf-deploys/latest-status",
		"/apps/:appID/envs/:envName/bkmsapp-deploys/latest-status",
	)
	defer obs.Finish()
	h.getLatestAppModelDeployStatus(c, appruntime.FrameworkTAF, obs)
}
