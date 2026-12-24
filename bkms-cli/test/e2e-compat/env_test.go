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
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// envConfig 从环境变量读取的兼容性测试配置。
type envConfig struct {
	APIUrl      string `env:"BKMS_API_URL,required"`
	Username    string `env:"BKMS_USERNAME,required"`
	Token       string `env:"BKMS_TOKEN,required"`
	WorkspaceID string `env:"BKMS_WORKSPACE_ID,required"`
	AppID       string `env:"BKMS_APP_ID,required"`
	EnvName     string `env:"BKMS_ENV_NAME,required"`

	// CLI 被测产物路径（必填）
	Bin string `env:"BKMS_CLI_BIN,required"`
	// Version 被测版本号（如 1.0.1）；未设置时从 `bkms-cli version` 输出解析
	Version string `env:"BKMS_CLI_VERSION"`
	// ClusterID 创建临时环境时使用的集群 ID（可选）；未设置时从被测环境的 cluster 字段解析
	ClusterID string `env:"BKMS_CLUSTER_ID"`
	// PFRemotePort port-forward 场景的目标端口（可选），需为 BKMS_APP_ID 实例上实际监听的端口，默认 8080
	PFRemotePort string `env:"BKMS_PF_REMOTE_PORT"`
}

// loadEnvConfig 解析并校验必填环境变量。
func loadEnvConfig() (*envConfig, error) {
	cfg := new(envConfig)
	fields := []struct {
		key string
		dst *string
	}{
		{"BKMS_API_URL", &cfg.APIUrl},
		{"BKMS_USERNAME", &cfg.Username},
		{"BKMS_TOKEN", &cfg.Token},
		{"BKMS_WORKSPACE_ID", &cfg.WorkspaceID},
		{"BKMS_APP_ID", &cfg.AppID},
		{"BKMS_ENV_NAME", &cfg.EnvName},
		{"BKMS_CLI_BIN", &cfg.Bin},
		{"BKMS_CLI_VERSION", &cfg.Version},
		{"BKMS_CLUSTER_ID", &cfg.ClusterID},
		{"BKMS_PF_REMOTE_PORT", &cfg.PFRemotePort},
	}
	var missing []string
	for _, f := range fields {
		v := strings.TrimSpace(os.Getenv(f.key))
		if v == "" {
			if f.key == "BKMS_CLI_VERSION" || f.key == "BKMS_CLUSTER_ID" || f.key == "BKMS_PF_REMOTE_PORT" {
				continue
			}
			missing = append(missing, f.key)
		}
		*f.dst = v
	}
	if cfg.PFRemotePort == "" {
		cfg.PFRemotePort = "8080"
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required env vars: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

// configFile 写入 CLI 配置的 yaml 结构（字段名与 bkms-cli 配置一致）。
type configFile struct {
	BkmsBaseURL string `yaml:"bkmsBaseUrl"`
	Username    string `yaml:"username,omitempty"`
	AccessToken string `yaml:"accessToken,omitempty"`
	Defaults    struct {
		WorkspaceID string `yaml:"workspaceID,omitempty"`
	} `yaml:"defaults,omitempty"`
}

// writeConfig 生成隔离的 CLI 配置文件，避免污染 ~/.bkms。
func writeConfig(workDir string, cfg *envConfig, authenticated bool) (string, error) {
	c := &configFile{BkmsBaseURL: cfg.APIUrl}
	if authenticated {
		c.Username = cfg.Username
		c.AccessToken = cfg.Token
		c.Defaults.WorkspaceID = cfg.WorkspaceID
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("marshal config: %w", err)
	}
	p := filepath.Join(workDir, "bkms-compat-config.yaml")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", fmt.Errorf("write config: %w", err)
	}
	return p, nil
}
