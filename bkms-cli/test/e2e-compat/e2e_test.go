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

// Package e2ecompat_test 提供 bkms-cli 历史版本兼容性 API E2E 测试。
//
// 每个历史版本使用其 GitHub Release 产物（仅 linux/amd64）真实调用测试环境 API，
// 逐条覆盖该版本完整命令清单（manifests 增量文件累积而成）中的全部可执行命令。
//
// 并发模型（依据见 README.md「并发模型」）：
//   - 不同版本之间由流水线按版本号从小到大逐个串行执行，禁止并行；
//   - 同一版本内的场景互相独立，可由 ginkgo 多进程并行执行；
//   - 每个 ginkgo 进程在 BeforeSuite 中独立登录并创建自己的共享临时 App。
package e2ecompat_test

import (
	"os"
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

	// 覆盖度校验：本版本完整清单中每条命令都必须注册了场景
	var missing []string
	for _, cmd := range compatCtx.manifest {
		if !registeredCommands[cmd] {
			missing = append(missing, cmd)
		}
	}
	Expect(missing).To(BeEmpty(),
		"manifest v%s has commands without test scenarios: %s",
		compatCtx.ver.raw, strings.Join(missing, ", "))

	var err error
	compatBase, err = newSuite(compatCtx)
	Expect(err).NotTo(HaveOccurred())

	// 准备共享临时资源（仅本版本使用，AfterSuite 中清理）
	compatBase.prepareShared()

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

// commandIt 按当前版本命令清单注册单条命令的兼容性规格（清单外的命令不注册）。
// 规格之间相互独立，可被 Ginkgo 并行调度。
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
