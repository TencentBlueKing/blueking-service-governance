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
// 版本间串行执行；同一版本内场景相互独立，可多进程并行。
package e2ecompat_test

import (
	"os"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var (
	// 树构建阶段加载上下文，用于按清单注册 It。
	compatCtx, compatCtxErr = loadCompatContext()
	compatBase              *compatSuite
	// registeredCommands 记录已注册场景的命令，用于校验清单覆盖。
	registeredCommands = make(map[string]bool)
)

var _ = BeforeSuite(func() {
	Expect(compatCtxErr).NotTo(HaveOccurred())

	// 清单中的命令都必须有对应场景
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

	// 共享临时资源，AfterSuite 中清理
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

func TestCompat(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "bkms-cli 历史版本矩阵测试 Suite")
}

// commandIt 为清单内的命令注册规格，清单外的命令不注册。
func commandIt(cmd string, body func(s *compatSuite)) {
	if compatCtxErr != nil || !compatCtx.hasCommand(cmd) {
		return
	}
	registeredCommands[cmd] = true
	It(cmd, func() {
		if compatBase == nil {
			Fail("compat suite is not initialized")
		}
		// 每个规格使用独立的 suite 副本
		sub := *compatBase
		body(&sub)
	})
}
