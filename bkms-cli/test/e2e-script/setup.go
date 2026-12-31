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

package e2escript_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/internal/e2eutil"
)

// configFileName 脚本工作目录下的 CLI 配置文件名。
const configFileName = "bkms-e2e-config.yaml"

// envConfig 持有从环境变量中读取的 E2E 配置，缺失任一项则报错。
type envConfig struct {
	e2eutil.Env

	// RolloutStrategy 可选：工作空间内已存在的 rollout 策略 ID 或名称，未设置时跳过依赖它的用例
	RolloutStrategy string `env:"BKMS_ROLLOUT_STRATEGY"`
}

// setup 是已认证场景的 Setup 钩子，每个脚本执行前调用一次。
func setup(env *testscript.Env) error {
	cfg, err := loadEnvConfig()
	if err != nil {
		return err
	}

	binPath, err := findBinary()
	if err != nil {
		return err
	}

	cfgPath := filepath.Join(env.WorkDir, configFileName)
	if err = e2eutil.WriteConfig(cfgPath, &cfg.Env, true); err != nil {
		return err
	}

	injectEnv(env, cfg, binPath, cfgPath)

	return e2eutil.Login(binPath, cfgPath, &cfg.Env)
}

// setupUnauth 是未认证场景的 Setup 钩子：配置仅含 API 地址，不执行 login。
func setupUnauth(env *testscript.Env) error {
	cfg, err := loadEnvConfig()
	if err != nil {
		return err
	}

	binPath, err := findBinary()
	if err != nil {
		return err
	}

	cfgPath := filepath.Join(env.WorkDir, configFileName)
	if err = e2eutil.WriteConfig(cfgPath, &cfg.Env, false); err != nil {
		return err
	}

	injectEnv(env, cfg, binPath, cfgPath)
	return nil
}

// loadEnvConfig 解析所有必填 BKMS_* 环境变量。
func loadEnvConfig() (*envConfig, error) {
	cfg := new(envConfig)
	if err := e2eutil.LoadEnv(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// findBinary 查找 bkms-cli 可执行文件，优先取 BKMS_CLI_BIN，
// 否则在 build 目录（可由 BKMS_CLI_BUILD_DIR 覆盖）中按候选名依次探测。
func findBinary() (string, error) {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	if p := os.Getenv("BKMS_CLI_BIN"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("BKMS_CLI_BIN=%q: file not found", p)
		}
		return p, nil
	}

	buildDir := os.Getenv("BKMS_CLI_BUILD_DIR")
	if buildDir == "" {
		buildDir = "build"
	}

	candidates := []string{
		filepath.Join(buildDir, "bkms-cli-e2e"+ext),
		filepath.Join(buildDir, fmt.Sprintf("bkms-cli-%s-%s%s", runtime.GOOS, runtime.GOARCH, ext)),
		filepath.Join(buildDir, "bkms-cli"+ext),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			abs, err := filepath.Abs(p)
			if err != nil {
				return "", err
			}
			return abs, nil
		}
	}
	return "", fmt.Errorf("bkms-cli binary not found; set BKMS_CLI_BIN or run 'make e2e-build' first")
}

// injectEnv 注入脚本所需的全部环境变量（testscript 默认只传递 PATH）。
// UNIQUE 为脚本独享时间戳，用于生成无冲突的资源名。
func injectEnv(env *testscript.Env, cfg *envConfig, binPath, cfgPath string) {
	unique := fmt.Sprintf("e2e-%d", time.Now().UnixMilli())

	env.Setenv("BKMS_CLI_BIN", binPath)
	env.Setenv("BKMS_CLI_CONFIG", cfgPath)
	env.Setenv("BKMS_API_URL", cfg.APIUrl)
	env.Setenv("BKMS_USERNAME", cfg.Username)
	// BKMS_TOKEN 不注入：testscript 失败时会打印全部脚本变量，脚本需要 token 时用 logintoken 命令
	env.Setenv("BKMS_WORKSPACE_ID", cfg.WorkspaceID)
	env.Setenv("BKMS_APP_ID", cfg.AppID)
	env.Setenv("BKMS_ENV_NAME", cfg.EnvName)
	env.Setenv("BKMS_ROLLOUT_STRATEGY", cfg.RolloutStrategy)
	env.Setenv("UNIQUE", unique)

	// txtar 内嵌文件段中 $VAR 不展开，含唯一名的 fixture 只能在此生成
	env.Setenv("APP_SPEC", writeAppSpec(env.WorkDir, unique))
}

// writeAppSpec 生成带唯一 name 的 trpc app spec 文件并返回其路径。
// 写入失败时返回空串，脚本会因找不到文件而自然失败。
func writeAppSpec(workDir, unique string) string {
	spec := fmt.Sprintf(`name: %s
framework: trpc
language: go
buildConfig:
  sourceType: imageRegistry
  imageBuildConfig:
    name: mirrors.example.com/test/e2e-image
appModelSpec:
  command: ["/usr/local/trpc/bin/server"]
  envVars:
    - key: E2E_SECRET
      value: e2e-secret-value
      description: e2e sensitive var
      isSensitive: true
frameworkConfigFile:
  name: trpc_go.yaml
  mountDir: /usr/local/trpc/conf
`, unique)

	path := filepath.Join(workDir, "app-spec.yaml")
	if err := os.WriteFile(path, []byte(spec), 0o600); err != nil {
		return ""
	}
	return path
}
