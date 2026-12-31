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

// Package apierrs 把北极星配置的领域错误映射为 API 错误的规则
package apierrs

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
	polarisprovider "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/polaris"
)

// ClientRules 调用方输入导致的北极星错误（Token、权限、服务不存在、不允许修改的字段、资源名不合法、接入点不匹配等），
// 映射为 INVALID_REQUEST；其余错误交给错误出口处理
var ClientRules = bkerrs.Rules(
	bkerrs.WhenIs(polarisprovider.ErrUnauthorized, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("polaris token is invalid or has no write permission")),
	bkerrs.WhenIs(polarisprovider.ErrServiceNotFound, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("polaris service not found")),
	bkerrs.WhenAs(func(err error, exists *polarisprovider.ServiceAlreadyExistsError) *bkerrs.Error {
		return bkerrs.Wrapf(err, bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("Polaris service %s already exists in namespace %s. Choose a new name or import the service"),
			exists.Name, exists.Namespace)
	}),
	bkerrs.WhenIs(polaris.ErrOperatorEmpty, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("polaris config operator cannot be empty")),
	bkerrs.WhenIs(polaris.ErrNotManaged, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("this field can only be set for platform-created polaris services")),
	bkerrs.WhenAs(func(err error, nameErr *polaris.InvalidResourceNameError) *bkerrs.Error {
		return bkerrs.Wrapf(err, bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("polaris resource name %s generated for environment %s is invalid"),
			nameErr.Name, nameErr.EnvName)
	}),
	bkerrs.WhenIs(polaris.ErrAccessPointMismatch, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("scope environments must use the same polaris access point")),
	bkerrs.WhenIs(polaris.ErrScopeEnvRequired, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("scope environments are required to determine the polaris access point")),
	bkerrs.WhenIs(polaris.ErrInvalidNamespace, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("polaris namespace is not available for the access point")),
	bkerrs.WhenIs(polaris.ErrServiceTokenRequired, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("polarisToken is required when importing an existing polaris service")),
	bkerrs.WhenIs(polaris.ErrWeightFactorUnsupported, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the polaris access point does not support weight factor or dynamic weight")),
	bkerrs.WhenIs(accesspoint.ErrClusterNotBound, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("cluster is not bound to any polaris access point")),
	bkerrs.WhenIs(accesspoint.ErrAccessPointNotFound, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("polaris access point not found")),
)
