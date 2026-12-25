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
	"strconv"
	"strings"

	"github.com/rogpeppe/go-internal/testscript"
	"gopkg.in/yaml.v3"
)

// customCmds 返回脚本中可用的自定义命令映射。
// jsonhas / jsonfield 读取上一条 exec 的输出；加 ! 前缀为反向断言。
func customCmds() map[string]func(ts *testscript.TestScript, neg bool, args []string) {
	return map[string]func(ts *testscript.TestScript, neg bool, args []string){
		"jsonhas":     cmdJSONHas,
		"jsonfield":   cmdJSONField,
		"outputequal": cmdOutputEqual,
		"logintoken":  cmdLoginToken,
	}
}

// cmdLoginToken 用 BKMS_TOKEN 执行 login --access-token：logintoken
// token 从测试进程环境读取，不进入脚本变量，避免出现在失败日志中。
func cmdLoginToken(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) != 0 {
		ts.Fatalf("logintoken: no arguments expected")
	}
	token := os.Getenv("BKMS_TOKEN")
	if token == "" {
		ts.Fatalf("logintoken: BKMS_TOKEN is not set")
	}

	err := ts.Exec(ts.Getenv("BKMS_CLI_BIN"), "login", "--access-token", token)
	if neg && err == nil {
		ts.Fatalf("logintoken: unexpected success")
	}
	if !neg && err != nil {
		ts.Fatalf("logintoken: %v", err)
	}
}

// cmdJSONHas 断言 stdout 是 JSON 且含指定字段：jsonhas <path>...
// path 为点分路径，如 preStop.exec.shCommand；数组用下标，如 0.name。
func cmdJSONHas(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) == 0 {
		ts.Fatalf("jsonhas: at least one key required")
	}

	raw := ts.ReadFile("stdout")
	data := parseJSONStdout(ts, "jsonhas", raw)

	for _, path := range args {
		_, has := lookupJSONPath(data, path)
		if neg && has {
			ts.Fatalf("jsonhas: key %q unexpectedly present in JSON output\nstdout: %s", path, raw)
		}
		if !neg && !has {
			ts.Fatalf("jsonhas: key %q not found in JSON output\nstdout: %s", path, raw)
		}
	}
}

// cmdJSONField 断言 stdout 中指定字段的值与期望相符：jsonfield <path>=<expected>
// path 规则同 jsonhas；值按 fmt %v 格式化后比较（数字 18090、布尔 true、空串为空）。
func cmdJSONField(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) != 1 {
		ts.Fatalf("jsonfield: exactly one key=value argument required")
	}

	parts := strings.SplitN(args[0], "=", 2)
	if len(parts) != 2 {
		ts.Fatalf("jsonfield: argument must be key=value, got %q", args[0])
	}
	path, expected := parts[0], parts[1]

	raw := ts.ReadFile("stdout")
	data := parseJSONStdout(ts, "jsonfield", raw)

	val, has := lookupJSONPath(data, path)
	if !has {
		ts.Fatalf("jsonfield: key %q not found in JSON output\nstdout: %s", path, raw)
	}

	actual := fmt.Sprintf("%v", val)
	match := actual == expected
	if neg && match {
		ts.Fatalf("jsonfield: field %q unexpectedly equals %q", path, expected)
	}
	if !neg && !match {
		ts.Fatalf("jsonfield: field %q: got %q, want %q\nstdout: %s", path, actual, expected, raw)
	}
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

// parseJSONStdout 将 stdout 解析为任意 JSON 值，失败时终止脚本。
func parseJSONStdout(ts *testscript.TestScript, cmd, raw string) any {
	var data any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		ts.Fatalf("%s: stdout is not valid JSON: %v\nstdout: %s", cmd, err, raw)
	}
	return data
}

// lookupJSONPath 按点分路径查找 JSON 值，对象按键、数组按下标逐级访问。
// 值为 null 时视为存在（返回 nil, true）。
func lookupJSONPath(data any, path string) (any, bool) {
	cur := data
	for seg := range strings.SplitSeq(path, ".") {
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

// customCondition 提供脚本可用的自定义条件
func customCondition(cond string) (bool, error) {
	if name, ok := strings.CutPrefix(cond, "env:"); ok {
		return os.Getenv(name) != "", nil
	}
	return false, fmt.Errorf("unknown condition %q", cond)
}
