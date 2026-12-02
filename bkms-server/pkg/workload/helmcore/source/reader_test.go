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

package repo

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Masterminds/semver/v3"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
)

var _ = Describe("Test Reader", func() {
	var repoReader *Reader

	BeforeEach(func() {
		// TODO: Replace with a local helm repository for testing
		config := &bkmsapp.HelmRepoConfig{
			RepoURL:   testutil.HelmRegistryURL(),
			ChartName: "sample-app",
		}
		repoReader = NewReader(config)
	})

	Context("ReadFile", func() {
		It("should read Chart.yaml successfully", func() {
			content, err := repoReader.ReadFile(context.Background(), Version{Name: "0.1.0"}, "Chart.yaml")
			Expect(err).NotTo(HaveOccurred())
			Expect(string(content)).To(ContainSubstring("A minimal chart used for helm client tests"))
		})
		It("should return file not found error", func() {
			_, err := repoReader.ReadFile(context.Background(), Version{Name: "0.1.0"}, "non-existent-file.yaml")
			Expect(err).To(MatchError(ErrFileNotFound))
		})
	})

	Context("ListVersions", func() {
		It("should list versions successfully", func() {
			versions, err := repoReader.ListVersions(context.Background())
			Expect(err).NotTo(HaveOccurred())
			_, err = semver.StrictNewVersion(versions[0].Name)
			Expect(err).NotTo(HaveOccurred())
		})
	})
})

var _ = Describe("Reader with repo controlled chart name", func() {
	It("should only read the downloaded chart even if the chart name escapes the extracted dir", func() {
		secretDir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(secretDir, "secret.txt"), []byte("top-secret"), 0o600)).To(Succeed())

		// index 的 key 由仓库方控制，这里构造成从临时解压目录跳到 secretDir 的相对路径
		chartName := strings.Repeat("../", 30) + strings.TrimPrefix(secretDir, "/")
		srv := testutil.NewHelmRepoServer(chartName, "evil")
		DeferCleanup(srv.Close)

		r := NewReader(&bkmsapp.HelmRepoConfig{RepoURL: srv.URL, ChartName: chartName})
		node, err := r.ReadChartTree(context.Background(), Version{Name: "1.0.0"})
		Expect(err).NotTo(HaveOccurred())
		Expect(node.Name).To(Equal("evil"))
		Expect(node.Children).To(HaveLen(1))
		Expect(node.Children[0].Name).To(Equal("Chart.yaml"))
	})
})
