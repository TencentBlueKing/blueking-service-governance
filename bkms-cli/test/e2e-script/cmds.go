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
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/rogpeppe/go-internal/testscript"
	"gopkg.in/yaml.v3"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/internal/e2eutil"
)

// customCmds 返回脚本中可用的自定义命令：共用命令见 e2eutil.Cmds，另加 outputequal。
func customCmds() map[string]func(ts *testscript.TestScript, neg bool, args []string) {
	cmds := e2eutil.Cmds()
	cmds["outputequal"] = cmdOutputEqual
	return cmds
}

// cmdOutputEqual 以 -o json 与 -o yaml 分别执行同一条 CLI 命令
func cmdOutputEqual(ts *testscript.TestScript, neg bool, args []string) {
	if neg {
		ts.Fatalf("outputequal: negation is not supported")
	}
	if len(args) == 0 {
		ts.Fatalf("outputequal: CLI arguments required")
	}

	yamlOut := execWithFormat(ts, args, "yaml")
	jsonOut := execWithFormat(ts, args, "json")

	var fromJSON any
	if err := json.Unmarshal([]byte(jsonOut), &fromJSON); err != nil {
		ts.Fatalf("outputequal: -o json output is not valid JSON: %v\nstdout: %s", err, jsonOut)
	}
	var fromYAML any
	if err := yaml.Unmarshal([]byte(yamlOut), &fromYAML); err != nil {
		ts.Fatalf("outputequal: -o yaml output is not valid YAML: %v\nstdout: %s", err, yamlOut)
	}
	// 经 JSON 往返统一数值类型（YAML 解码为 int，JSON 解码为 float64）
	normalizedYAML, err := json.Marshal(fromYAML)
	if err != nil {
		ts.Fatalf("outputequal: YAML output cannot be represented as JSON: %v\nstdout: %s", err, yamlOut)
	}
	var fromYAMLNormalized any
	if err = json.Unmarshal(normalizedYAML, &fromYAMLNormalized); err != nil {
		ts.Fatalf("outputequal: normalize YAML output: %v", err)
	}

	if !reflect.DeepEqual(fromJSON, fromYAMLNormalized) {
		ts.Fatalf("outputequal: -o json and -o yaml differ\njson: %s\nyaml: %s", jsonOut, yamlOut)
	}
}

// execWithFormat 以指定输出格式执行 CLI 并返回 stdout。
func execWithFormat(ts *testscript.TestScript, args []string, format string) string {
	cmdArgs := append(append([]string{}, args...), "-o", format)
	err := ts.Exec(ts.Getenv("BKMS_CLI_BIN"), cmdArgs...)
	out := ts.ReadFile("stdout")
	if err != nil && strings.TrimSpace(out) == "" {
		ts.Fatalf("outputequal: %s -o %s failed: %v\nstderr: %s",
			strings.Join(args, " "), format, err, ts.ReadFile("stderr"))
	}
	return out
}

// customCondition 提供脚本可用的自定义条件
func customCondition(cond string) (bool, error) {
	if name, ok := strings.CutPrefix(cond, "env:"); ok {
		return os.Getenv(name) != "", nil
	}
	return false, fmt.Errorf("unknown condition %q", cond)
}
