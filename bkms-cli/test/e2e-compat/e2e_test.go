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

// Package e2ecompat_test 兼容性测试入口：按冻结清单逐条执行场景并校验覆盖度。
package e2ecompat_test

import (
	"sort"
	"strings"
	"testing"
)

// TestCompat 串行执行当前版本清单中的全部命令场景。
// 不调用 t.Parallel()：所有场景共享真实测试环境资源，必须串行。
func TestCompat(t *testing.T) {
	s := newSuite(t)

	// 覆盖度校验：清单中每条命令都必须有对应场景，且场景集合不包含清单外的命令
	var missing, unexpected []string
	scenarioSet := make(map[string]bool, len(scenarios))
	for cmd := range scenarios {
		scenarioSet[cmd] = true
	}
	manifestSet := make(map[string]bool, len(s.manifest))
	for _, cmd := range s.manifest {
		manifestSet[cmd] = true
		if _, ok := scenarios[cmd]; !ok {
			missing = append(missing, cmd)
		}
	}
	for cmd := range scenarioSet {
		if !manifestSet[cmd] {
			unexpected = append(unexpected, cmd)
		}
	}
	sort.Strings(missing)
	sort.Strings(unexpected)
	if len(missing) > 0 {
		t.Fatalf("manifest v%s has commands without test scenarios: %s",
			s.ver.raw, strings.Join(missing, ", "))
	}
	if len(unexpected) > 0 {
		t.Logf("scenarios for other versions (not in v%s manifest): %s",
			s.ver.raw, strings.Join(unexpected, ", "))
	}

	// 准备共享临时资源（仅本版本使用，测试结束清理）
	s.prepareShared()

	t.Logf("testing bkms-cli v%s with %d commands", s.ver.raw, len(s.manifest))

	for _, cmd := range s.manifest {
		cmd := cmd
		scenario := scenarios[cmd]
		t.Run(cmd, func(t *testing.T) {
			// 每个子测试使用独立的 compatSuite 副本，使 FailNow 作用于当前子测试
			sub := *s
			sub.t = t
			scenario(&sub)
		})
	}
}
