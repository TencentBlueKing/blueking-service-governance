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
	"os"
	"sort"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestCompat(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "bkms-cli 历史版本兼容性 E2E Suite")
}

var (
	// 兼容性测试上下文在 Ginkgo 树构建阶段加载，用于按冻结清单动态注册 It。
	compatCtx, compatCtxErr = loadCompatContext()
	compatBase              *compatSuite
	// registeredCommands 记录树构建阶段注册的场景命令，用于校验清单覆盖度。
	registeredCommands = make(map[string]bool)
)

var _ = BeforeSuite(func() {
	Expect(compatCtxErr).NotTo(HaveOccurred())

	var err error
	compatBase, err = newSuite(compatCtx)
	Expect(err).NotTo(HaveOccurred())

	// 准备共享临时资源（仅本版本使用，AfterSuite 中清理）
	compatBase.prepareShared()

	// 覆盖度校验：本版本完整清单中每条命令都必须注册了场景
	var missing, unexpected []string
	manifestSet := make(map[string]bool, len(compatCtx.manifest))
	for _, cmd := range compatCtx.manifest {
		manifestSet[cmd] = true
		if !registeredCommands[cmd] {
			missing = append(missing, cmd)
		}
	}
	for cmd := range registeredCommands {
		if !manifestSet[cmd] {
			unexpected = append(unexpected, cmd)
		}
	}
	sort.Strings(missing)
	sort.Strings(unexpected)
	Expect(missing).To(BeEmpty(),
		"manifest v%s has commands without test scenarios: %s",
		compatCtx.ver.raw, strings.Join(missing, ", "))
	if len(unexpected) > 0 {
		GinkgoWriter.Printf("scenarios for other versions (not in v%s manifest): %s\n",
			compatCtx.ver.raw, strings.Join(unexpected, ", "))
	}

	GinkgoWriter.Printf("testing bkms-cli v%s with %d commands\n",
		compatCtx.ver.raw, len(compatCtx.manifest))
})

var _ = AfterSuite(func() {
	if compatBase == nil {
		return
	}
	compatBase.cleanupApp(compatBase.appID)
	_ = os.RemoveAll(compatBase.workDir)
})

// commandIt 按当前版本冻结清单注册单条命令的兼容性规格。
// 不并行执行：所有场景共享真实测试环境资源，必须串行。
func commandIt(cmd string, body func(s *compatSuite)) {
	if compatCtxErr != nil || !compatCtx.hasCommand(cmd) {
		return
	}
	registeredCommands[cmd] = true
	It(cmd, func() {
		if compatBase == nil {
			Fail("compat suite is not initialized")
		}
		// 每个规格使用独立的 compatSuite 副本，避免场景间相互影响
		sub := *compatBase
		body(&sub)
	})
}
