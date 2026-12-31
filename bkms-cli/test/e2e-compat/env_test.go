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

package e2ecompat_test

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/internal/e2eutil"
)

// envConfig 从环境变量读取的兼容性测试配置。
type envConfig struct {
	e2eutil.Env

	// Bin 被测 CLI 路径（必填）
	Bin string `env:"BKMS_CLI_BIN,required,notEmpty"`
	// Version 被测版本号；未设置时从 `bkms-cli version` 解析
	Version string `env:"BKMS_CLI_VERSION"`
	// ClusterID 创建临时环境用的集群 ID（可选），未设置时从被测环境解析
	ClusterID string `env:"BKMS_CLUSTER_ID"`
	// PFRemotePort port-forward 目标端口（可选），默认 80
	PFRemotePort string `env:"BKMS_PF_REMOTE_PORT" envDefault:"80"`
}

// loadEnvConfig 解析并校验必填环境变量。
func loadEnvConfig() (*envConfig, error) {
	cfg := new(envConfig)
	if err := e2eutil.LoadEnv(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}
