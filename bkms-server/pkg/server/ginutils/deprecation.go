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

package ginutils

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/urlmask"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/apitracking"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
)

const (
	// HeaderDeprecation 标识已废弃 HTTP 路由的响应头。
	HeaderDeprecation = "Deprecation"
	// DeprecationValueTrue 表示路由已废弃。
	DeprecationValueTrue = "true"
	// deprecatedRouteEventName 旧路由观测日志的事件名。
	deprecatedRouteEventName = "deprecated_route"
	// unknownDeprecatedRoute 未匹配 Gin 路由模板时的兜底标签，避免原始 URL 造成高基数。
	unknownDeprecatedRoute = "unknown"
	// maxDeprecatedUserAgentLen 日志中记录的 User-Agent 最大长度。
	maxDeprecatedUserAgentLen = 512
)

// DeprecatedRouteObserver 负责在已废弃旧路由上写入 Deprecation 响应头，并在请求结束时上报指标与结构化日志。
//
// 典型用法：
//
//	obs := ginutils.BeginDeprecatedRoute(c, "/apps/:appID/startup-config")
//	defer obs.Finish()
//	// 加载应用后补充资源上下文：
//	obs.SetApp(app.WorkspaceID, app.ID)
type DeprecatedRouteObserver struct {
	c           *gin.Context
	route       string
	successor   string
	workspaceID string
	appID       string
	finished    bool
}

// BeginDeprecatedRoute 标记本次请求命中了已废弃旧路由，立即写入 Deprecation 响应头。
// 路由标识自动取自 c.FullPath()（与入站请求指标口径一致），未匹配路由模板时归类为 "unknown"；
// successor 仅记录于结构化观测日志，用于标识对应的替代路由。
// 调用方应通过 defer obs.Finish() 确保无论请求成功还是提前中止都会记录观测数据。
func BeginDeprecatedRoute(c *gin.Context, successor string) *DeprecatedRouteObserver {
	return BeginDeprecatedRouteVariant(c, "", successor)
}

// BeginDeprecatedRouteVariant 标记同一路由下的某个废弃分支（如按请求体 type 区分的兼容入口），
// 在 c.FullPath() 后追加 "#<variant>" 作为观测路由标识。
func BeginDeprecatedRouteVariant(c *gin.Context, variant, successor string) *DeprecatedRouteObserver {
	c.Header(HeaderDeprecation, DeprecationValueTrue)
	return &DeprecatedRouteObserver{
		c:           c,
		route:       resolveDeprecatedRoute(c, variant),
		successor:   successor,
		workspaceID: c.Param("workspaceID"),
		appID:       c.Param("appID"),
	}
}

// resolveDeprecatedRoute 从 Gin 上下文提取低基数的观测路由标识。
// c.FullPath() 返回路由注册时的纯路径模板（不含实际路径参数值，也不含 GET 查询参数）；
// 若请求未经过 Gin 路由树匹配导致 FullPath 为空，统一兜底为 "unknown"，避免原始 URL 造成 Prometheus 标签基数膨胀。
func resolveDeprecatedRoute(c *gin.Context, variant string) string {
	route := c.FullPath()
	if route == "" {
		route = unknownDeprecatedRoute
	}
	if variant != "" {
		return route + "#" + variant
	}
	return route
}

// SetApp 在应用加载或请求体解析后补充工作空间与应用的标识，便于定位调用方。
func (o *DeprecatedRouteObserver) SetApp(workspaceID, appID string) {
	if o == nil {
		return
	}
	if workspaceID != "" {
		o.workspaceID = workspaceID
	}
	if appID != "" {
		o.appID = appID
	}
}

// Finish 上报旧路由调用的 Prometheus 指标与结构化日志（幂等，仅生效一次）。
func (o *DeprecatedRouteObserver) Finish() {
	if o == nil || o.finished || o.c == nil || o.c.Request == nil {
		return
	}
	o.finished = true

	req := o.c.Request
	ctx := req.Context()
	client, cli := apitracking.ResolveClient(req)

	metrics.DeprecatedRouteCalled(o.route, req.Method, client, cli.Version)

	username := ""
	if result, ok := auth.GetResult(ctx); ok {
		username = result.RequestUser.GetID()
	}
	log.WarnAttrs(
		ctx,
		"deprecated legacy route called",
		slog.String("event", deprecatedRouteEventName),
		slog.String("route", o.route),
		slog.String("method", req.Method),
		slog.String("successor", o.successor),
		slog.String("client", client),
		slog.String("cli_version", cli.Version),
		slog.String("user_agent", urlmask.TruncateUTF8(req.UserAgent(), maxDeprecatedUserAgentLen)),
		slog.String("username", username),
		slog.String("workspace_id", o.workspaceID),
		slog.String("app_id", o.appID),
		slog.Int("status", o.c.Writer.Status()),
	)
}
