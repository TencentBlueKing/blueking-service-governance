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

// Package apierrs 把 AppModel 部署的领域错误映射为 API 错误的规则，供实例、跨环境部署等 handler 共用
package apierrs

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
)

// Rules 环境当前的部署不满足基于它的操作（仅更新配置、原地 / 灰度更新实例等）的业务错误
var Rules = bkerrs.Rules(
	bkerrs.WhenIs(appmodeldeploy.ErrEnvNotDeployed, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("only deployed environments support this update method")),
	bkerrs.WhenIs(appmodeldeploy.ErrWorkloadNotSupportInplace, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the current workload type does not support in-place update")),
	bkerrs.WhenIs(appmodeldeploy.ErrImageRepoChanged, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("app or workspace registry settings changed; redeploy before updating instances")),
)
