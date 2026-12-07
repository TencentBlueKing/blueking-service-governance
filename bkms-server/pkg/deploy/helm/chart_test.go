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

package helm_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/helm"
)

var _ = Describe("PullChart", func() {
	It("should load the downloaded chart even if the chart name escapes the extracted dir", func() {
		// 在临时目录外放一个可被当作 chart 加载的目录
		outsideDir := GinkgoT().TempDir()
		Expect(os.WriteFile(
			filepath.Join(outsideDir, "Chart.yaml"), []byte("apiVersion: v2\nname: outside\nversion: 1.0.0\n"), 0o600,
		)).To(Succeed())

		// index 的 key 由仓库方控制，这里构造成从临时解压目录跳到 outsideDir 的相对路径
		chartName := strings.Repeat("../", 30) + strings.TrimPrefix(outsideDir, "/")
		srv := testutil.NewHelmRepoServer(chartName, "evil")
		DeferCleanup(srv.Close)

		ch, _, err := helm.PullChart(context.Background(), srv.URL, chartName, "1.0.0", "", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(ch.Name()).To(Equal("evil"))
	})
})
