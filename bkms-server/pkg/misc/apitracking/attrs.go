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

package apitracking

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/urlmask"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

const (
	// EventName 事件名
	EventName = "api_call"
	// schemaVersion 字段版本，字段变更时递增
	schemaVersion = 2

	// deprecatedMetaContextKey 在 gin.Context 中记录本次请求是否命中已废弃路由及分支标识
	deprecatedMetaContextKey = "_bkms_apitracking_deprecated"
)

type deprecatedMeta struct {
	variant string
}

type userInfo struct {
	username string
	tenantID string
}

// MarkDeprecated 标记本次请求命中了已废弃路由（或同路由下的废弃分支，variant 为空表示整路由废弃），
// 由 HTTPLogMiddleware 在请求结束时写入 api_call 追踪日志的 deprecated / deprecated_variant 字段。
// 仅在请求进入 handler 后调用，因此被鉴权/CSRF 等前置中间件拦截（如 401/403）的请求不带该标记。
// 同一请求重复调用时，空 variant 不会覆盖已记录的非空 variant。
func MarkDeprecated(c *gin.Context, variant string) {
	if c == nil {
		return
	}
	if variant == "" {
		if raw, ok := c.Get(deprecatedMetaContextKey); ok {
			if existing, ok := raw.(deprecatedMeta); ok && existing.variant != "" {
				return
			}
		}
	}
	c.Set(deprecatedMetaContextKey, deprecatedMeta{variant: variant})
}

// Attrs 返回追踪字段，未匹配路由时为 nil；须在 c.Next() 后调用
func Attrs(c *gin.Context, names *HandlerNames) []slog.Attr {
	route := c.FullPath()
	if route == "" {
		return nil
	}
	req := c.Request
	client, cli := resolveClient(req)
	user := requestUser(req.Context())
	attrs := []slog.Attr{
		slog.String("event", EventName),
		slog.Int("schema", schemaVersion),
		slog.String("client", client),
		slog.String("cli_version", cli.Version),
		slog.String("os", cli.OS),
		slog.String("arch", cli.Arch),
		slog.String("device_id", cli.DeviceID),
		slog.String("user_agent", urlmask.TruncateUTF8(req.UserAgent(), maxUserAgentLen)),
		slog.String("username", user.username),
		slog.String("tenant_id", user.tenantID),
		slog.String("client_ip", c.ClientIP()),
		slog.String("handler", names.Lookup(c.HandlerName(), req.Method, route)),
		slog.String("method", req.Method),
		slog.String("route", route),
		slog.String("path", req.URL.Path),
		slog.String("query", urlmask.Query(req.URL.RawQuery)),
		slog.Int("status", c.Writer.Status()),
	}
	if raw, ok := c.Get(deprecatedMetaContextKey); ok {
		if meta, ok := raw.(deprecatedMeta); ok {
			// 命中废弃路径时固定成对输出 deprecated 与 deprecated_variant（整路由废弃为 ""），
			// 避免日志平台按 deprecated_variant 分组聚合时因字段缺失丢弃整路由废弃记录。
			attrs = append(
				attrs,
				slog.Bool("deprecated", true),
				slog.String("deprecated_variant", meta.variant),
			)
		}
	}
	return attrs
}

// requestUser 返回用户名与租户，认证失败时为空
func requestUser(ctx context.Context) userInfo {
	var info userInfo
	if result, ok := auth.GetResult(ctx); ok {
		info.username = result.RequestUser.GetID()
		info.tenantID = result.RequestUser.GetProfile().TenantID
	}
	if resolved, ok := tenant.GetTenantID(ctx); ok {
		info.tenantID = resolved
	}
	return info
}
