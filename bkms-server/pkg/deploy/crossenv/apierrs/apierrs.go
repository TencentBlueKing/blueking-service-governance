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

// Package apierrs 把跨环境部署逐环境校验与下发的领域错误映射为 API 错误的规则
package apierrs

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	batchreleaseapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv"
)

// Rules 跨环境部署单个环境不满足下发条件的业务错误，并组合发布策略与分批发布的规则（如分批发布进行中）。
// 逐环境结果通过 bkerrs.RenderError(c, err, Rules) 渲染，全局规则由它统一应用；未命中的错误按错误出口的规则定码
var Rules = bkerrs.Rules(
	bkerrs.WhenIs(crossenv.ErrEnvUninstalling, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the environment is being uninstalled, deployment is not allowed for now")),
	bkerrs.WhenIs(appmodeldeploy.ErrEnvNotDeployed, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("only deployed environments support this update method")),
	bkerrs.WhenIs(crossenv.ErrEnvRolledBack, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the environment has been rolled back, please redeploy")),
	bkerrs.WhenIs(crossenv.ErrInplaceNotSupportedOnFederation, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("in-place restart is not supported on federation clusters")),
	bkerrs.WhenIs(appmodeldeploy.ErrWorkloadNotSupportInplace, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the current workload type does not support in-place restart")),
	batchreleaseapierrs.Rules,
)
