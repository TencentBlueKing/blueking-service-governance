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
	"github.com/gin-gonic/gin"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/apitracking"
)

const (
	// HeaderDeprecation 标识已废弃 HTTP 路由的响应头。
	HeaderDeprecation = "Deprecation"
	// DeprecationValueTrue 表示路由已废弃。
	DeprecationValueTrue = "true"
)

// MarkDeprecatedRoute 标记本次请求命中了已废弃旧路由：
// 立即写入 Deprecation 响应头，并在 apitracking 的 api_call 访问日志中记录 deprecated=true（deprecated_variant=""）。
// 仅统计进入 handler 的请求；在鉴权/CSRF 等前置中间件被拦截（如 401/403）的请求不写入该标记。
func MarkDeprecatedRoute(c *gin.Context) {
	MarkDeprecatedRouteVariant(c, "")
}

// MarkDeprecatedRouteVariant 标记同一路由下的废弃分支（如按请求体 type 区分的兼容入口）：
// 立即写入 Deprecation 响应头，并在 apitracking 的 api_call 访问日志中记录 deprecated=true 及 deprecated_variant。
// 仅统计进入 handler 的请求；在鉴权/CSRF 等前置中间件被拦截（如 401/403）的请求不写入该标记。
func MarkDeprecatedRouteVariant(c *gin.Context, variant string) {
	if c == nil {
		return
	}
	c.Header(HeaderDeprecation, DeprecationValueTrue)
	apitracking.MarkDeprecated(c, variant)
}
