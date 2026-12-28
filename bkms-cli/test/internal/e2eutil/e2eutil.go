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

// Package e2eutil 提供 e2e-script 与 e2e-compat 共用的环境加载、隔离配置与登录工具。
package e2eutil

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	cenv "github.com/caarlos0/env/v11"
	"gopkg.in/yaml.v3"
)

// ConfigEnvKey CLI 配置文件路径的环境变量。
const ConfigEnvKey = "BKMS_CLI_CONFIG"

// loginTimeout 单条 setup 命令的超时时间。
const loginTimeout = 2 * time.Minute

// Env 两套 E2E 共用的环境变量，嵌入各自的配置结构使用。
type Env struct {
	APIUrl      string `env:"BKMS_API_URL,required,notEmpty"`
	Username    string `env:"BKMS_USERNAME,required,notEmpty"`
	Token       string `env:"BKMS_TOKEN,required,notEmpty"`
	WorkspaceID string `env:"BKMS_WORKSPACE_ID,required,notEmpty"`
	AppID       string `env:"BKMS_APP_ID,required,notEmpty"`
	EnvName     string `env:"BKMS_ENV_NAME,required,notEmpty"`
}

// configFile CLI 配置文件中 E2E 需要的字段，只用各历史版本都支持的字段。
type configFile struct {
	BkmsBaseURL string `yaml:"bkmsBaseUrl"`
	Username    string `yaml:"username,omitempty"`
	AccessToken string `yaml:"accessToken,omitempty"`
	Defaults    struct {
		WorkspaceID string `yaml:"workspaceID,omitempty"`
	} `yaml:"defaults,omitempty"`
}

// LoadEnv 从环境变量解析 cfg（需嵌入 Env），缺少必填项时报错。
func LoadEnv(cfg any) error {
	if err := cenv.Parse(cfg); err != nil {
		return fmt.Errorf("missing required env vars: %w", err)
	}
	return nil
}

// WriteConfig 在 path 写入隔离的 CLI 配置；authenticated 为 false 时只写 API 地址。
func WriteConfig(path string, e *Env, authenticated bool) error {
	c := &configFile{BkmsBaseURL: e.APIUrl}
	if authenticated {
		c.Username = e.Username
		c.AccessToken = e.Token
		c.Defaults.WorkspaceID = e.WorkspaceID
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err = os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// CommandEnv 返回使用 cfgPath 作为 CLI 配置的子进程环境。
func CommandEnv(cfgPath string, extra ...string) []string {
	env := make([]string, 0, len(os.Environ())+1+len(extra))
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, ConfigEnvKey+"=") {
			env = append(env, kv)
		}
	}
	env = append(env, ConfigEnvKey+"="+cfgPath)
	return append(env, extra...)
}

// Login 用 token 登录并设置默认 workspace，错误信息中的 token 已脱敏。
func Login(bin, cfgPath string, e *Env) error {
	steps := [][]string{
		{"login", "--access-token", e.Token},
		{"workspace", "set", e.WorkspaceID},
	}
	for _, args := range steps {
		if out, err := run(bin, cfgPath, args...); err != nil {
			cmdline := strings.ReplaceAll(strings.Join(args, " "), e.Token, "******")
			return fmt.Errorf("setup cmd bkms-cli %s: %w\noutput: %s", cmdline, err, out)
		}
	}
	return nil
}

func run(bin, cfgPath string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // 固定执行被测二进制
	cmd.Env = CommandEnv(cfgPath)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
