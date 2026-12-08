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

package crossenv

import "github.com/pkg/errors"

var (
	// ErrEnvUninstalling 环境正在卸载，拒绝下发部署
	ErrEnvUninstalling = errors.New("app is being uninstalled from the environment")
	// ErrInplaceNotSupportedOnFederation 联邦集群不支持原地更新实例
	ErrInplaceNotSupportedOnFederation = errors.New("inplace update is not supported on federation cluster")
)
