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
	"net/http"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/apitracking"
)

// bkms-cli 从 v1.0.7 起支持 type=bkmsApp；更早版本（v1.0.1 ~ v1.0.6）在 deploy / component /
// appspec start-command / instance admin-cmd 等命令中直接按 app.Type == "trpc" / "taf" 分发，
// 收到 "bkmsApp" 会在客户端直接报错退出，连旧版 POST /apps 刚创建的应用也无法继续操作。
//
// 本文件在响应阶段对 < 1.0.7 的 bkms-cli 做二次投影：将 framework 为 trpc/taf 的 bkmsApp 的
// 响应 type 改写回 "trpc" / "taf"，让旧版 CLI 继续命中服务端已保留的旧路由兼容层；
// blank 等旧版本本就不支持的新框架保持 "bkmsApp"，非旧版 CLI 请求不做任何改写。
//
// Deprecated: bkmsApp 迁移兼容，待 < 1.0.7 的 bkms-cli 停止使用后删除。

const (
	bkmsAppMinCLIMajor uint64 = 1
	bkmsAppMinCLIMinor uint64 = 0
	bkmsAppMinCLIPatch uint64 = 7
)

// isLegacyAppTypeCLI 判断请求是否来自尚未支持 bkmsApp 的旧版 bkms-cli（< 1.0.7，含 <1.0.3）。
//
// Deprecated: bkmsApp 迁移兼容，待 < 1.0.7 的 bkms-cli 停止使用后删除。
func isLegacyAppTypeCLI(r *http.Request) bool {
	if r == nil {
		return false
	}
	cli, ok := apitracking.IdentifyCLI(r)
	return ok && cli.IsVersionBelow(bkmsAppMinCLIMajor, bkmsAppMinCLIMinor, bkmsAppMinCLIPatch)
}

// legacyCompatAppType 将 trpc/taf 框架的 bkmsApp 投影为旧版 type（"trpc" / "taf"），
// 其他类型或新框架（如 blank）保持原值。
//
// Deprecated: bkmsApp 迁移兼容，待 < 1.0.7 的 bkms-cli 停止使用后删除。
func legacyCompatAppType(app *bkmsapp.Application) string {
	if app.Type != bkmsapp.AppTypeBKMSApp {
		return app.Type
	}
	switch app.Framework {
	case appruntime.FrameworkTRPC:
		return bkmsapp.AppTypeTRPC //nolint:staticcheck // 旧版 bkms-cli 兼容投影
	case appruntime.FrameworkTAF:
		return bkmsapp.AppTypeTAF //nolint:staticcheck // 旧版 bkms-cli 兼容投影
	default:
		return app.Type
	}
}

// compatAppTypeForRequest 按请求端版本决定响应中的 app.Type：仅 < 1.0.7 的 bkms-cli 投影为旧 type。
//
// Deprecated: bkmsApp 迁移兼容，待 < 1.0.7 的 bkms-cli 停止使用后删除。
func compatAppTypeForRequest(r *http.Request, app *bkmsapp.Application) string {
	if !isLegacyAppTypeCLI(r) {
		return app.Type
	}
	return legacyCompatAppType(app)
}
