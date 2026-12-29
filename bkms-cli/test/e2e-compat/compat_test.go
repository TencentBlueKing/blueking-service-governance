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

// Package e2ecompat_test 用历史版本 CLI 真实调用当前 API，检验服务端兼容性。
// 场景为 scripts 下的 txtar 脚本，按被测版本的命令清单选取；版本间串行执行，同一版本内并行。
package e2ecompat_test

import (
	cryptorand "crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/internal/e2eutil"
)

const (
	// configFileName CLI 隔离配置文件名。
	configFileName = "bkms-compat-config.yaml"
	// testdataDir 多个脚本共用的 fixture 目录。
	testdataDir = "testdata"
)

// envVarKeyRe 环境变量 key 中不允许出现的字符。
var envVarKeyRe = regexp.MustCompile(`[^A-Za-z0-9]`)

// runner 单个版本的测试运行上下文，在所有脚本间共享。
type runner struct {
	ctx *compatContext
	// cfgPath 已认证的基础配置，脚本各自复制一份使用
	cfgPath string
	cfgData []byte
	// unique 本次运行的唯一标识，用于生成临时资源名
	unique string
	seq    atomic.Int64
	facts  *facts
}

// TestCompat 执行被测版本清单中全部命令的 txtar 场景。
func TestCompat(t *testing.T) {
	ctx, err := loadCompatContext()
	if err != nil {
		t.Fatalf("load compat context: %v", err)
	}
	files, err := ctx.scriptFiles()
	if err != nil {
		t.Fatal(err)
	}

	r, err := newRunner(t, ctx)
	if err != nil {
		t.Fatal(err)
	}
	sharedApp, err := r.createApp("compat-shared")
	if err != nil {
		t.Fatalf("create shared app: %v", err)
	}
	t.Cleanup(func() {
		if delErr := r.deleteApp(sharedApp); delErr != nil {
			t.Logf("cleanup shared app: %v", delErr)
		}
	})
	testdata, err := filepath.Abs(testdataDir)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("testing bkms-cli v%s with %d commands", ctx.ver.Raw, len(files))
	p := testscript.Params{
		Files: files,
		Setup: func(env *testscript.Env) error {
			return r.setup(env, sharedApp, testdata)
		},
		Cmds:      r.cmds(),
		Condition: r.condition,
	}
	if deadline, ok := t.Deadline(); ok {
		p.Deadline = deadline
	}
	testscript.Run(t, p)
}

// newRunner 用被测版本登录一次，生成各脚本共用的已认证配置。
func newRunner(t *testing.T, ctx *compatContext) (*runner, error) {
	cfgPath := filepath.Join(t.TempDir(), configFileName)
	if err := e2eutil.WriteConfig(cfgPath, &ctx.cfg.Env, false); err != nil {
		return nil, err
	}
	if err := e2eutil.Login(ctx.cfg.Bin, cfgPath, &ctx.cfg.Env); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, err
	}
	r := &runner{ctx: ctx, cfgPath: cfgPath, cfgData: data, unique: newUniqueSuffix()}
	r.facts = &facts{r: r}
	return r, nil
}

// setup 为每个脚本准备独享的配置文件与脚本变量（不注入 token）。
func (r *runner) setup(env *testscript.Env, sharedApp, testdata string) error {
	cfgPath := filepath.Join(env.WorkDir, configFileName)
	if err := os.WriteFile(cfgPath, r.cfgData, 0o600); err != nil {
		return err
	}
	cfg := r.ctx.cfg
	n := r.seq.Add(1)
	env.Setenv("HOME", env.WorkDir)
	env.Setenv(e2eutil.ConfigEnvKey, cfgPath)
	env.Setenv("BKMS_CLI_BIN", cfg.Bin)
	env.Setenv("BKMS_CLI_VERSION", r.ctx.ver.Raw)
	env.Setenv("BKMS_API_URL", cfg.APIUrl)
	env.Setenv("BKMS_WORKSPACE_ID", cfg.WorkspaceID)
	env.Setenv("BKMS_APP_ID", cfg.AppID)
	env.Setenv("BKMS_ENV_NAME", cfg.EnvName)
	env.Setenv("BKMS_PF_REMOTE_PORT", cfg.PFRemotePort)
	env.Setenv("SHARED_APP", sharedApp)
	env.Setenv("TESTDATA", testdata)
	env.Setenv("UNIQUE", r.unique)
	env.Setenv("SUFFIX", fmt.Sprintf("%s%d", r.unique[len(r.unique)-6:], n))
	env.Setenv("ENVVAR_KEY", fmt.Sprintf("COMPAT_%s_%d",
		strings.ToUpper(envVarKeyRe.ReplaceAllString(r.unique, "_")), n))
	return nil
}

// scriptFiles 返回清单中各命令的脚本路径；清单中的命令必须且只能有一个脚本。
func (c *compatContext) scriptFiles() ([]string, error) {
	var files, missing []string
	for _, cmd := range c.manifest {
		path, ok := c.scripts[cmd]
		if !ok {
			missing = append(missing, cmd)
			continue
		}
		files = append(files, path)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("manifest v%s has commands without scripts: %s",
			c.ver.Raw, strings.Join(missing, ", "))
	}
	return files, nil
}

// indexScripts 建立命令名到 txtar 路径的索引：文件名为命令名，空格换成下划线，子目录仅用于分组。
func indexScripts(dir string) (map[string]string, error) {
	scripts := make(map[string]string)
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(path) != ".txtar" {
			return nil
		}
		cmd := strings.ReplaceAll(strings.TrimSuffix(d.Name(), ".txtar"), "_", " ")
		if prev, dup := scripts[cmd]; dup {
			return fmt.Errorf("command %q has two scripts: %s, %s", cmd, prev, path)
		}
		scripts[cmd] = path
		return nil
	})
	return scripts, err
}

// newUniqueSuffix 生成不与其他运行冲突的唯一标识。
func newUniqueSuffix() string {
	buf := make([]byte, 2)
	_, _ = cryptorand.Read(buf)
	return fmt.Sprintf("compat-%04d%x", time.Now().Unix()%10000, buf)
}
