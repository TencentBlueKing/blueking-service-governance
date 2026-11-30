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

// Package rainbow 提供应用七彩石入口（页面地址）的 CLI 业务逻辑。
package rainbow

import (
	"context"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

// View 获取应用的七彩石入口，未配置时返回的 URL 为空。
func View(ctx context.Context, cli client.Client, appID string) (*client.RainbowTConfOutput, error) {
	return cli.GetRainbowTConf(ctx, appID)
}
