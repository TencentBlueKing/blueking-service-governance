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

package testutil

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
)

// NewHelmRepoServer 启动一个本地 Helm 仓库，index.yaml 中只有一个 key 为 entryKey 的条目，
// 以相对地址指向 1.0.0 版本的 chart 包，包内 Chart.yaml 的名称为 chartName。
// entryKey 与 chartName 可以不同，用于模拟仓库方构造的恶意 index。调用方负责 Close。
func NewHelmRepoServer(entryKey, chartName string) *httptest.Server {
	chartPkg := buildChartPackage(chartName)

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.yaml":
			_, _ = fmt.Fprintf(w,
				"apiVersion: v1\nentries:\n  %q:\n  - apiVersion: v2\n    name: %s\n    version: 1.0.0\n"+
					"    urls: [chart-1.0.0.tgz]\n",
				entryKey, chartName,
			)
		case "/chart-1.0.0.tgz":
			_, _ = w.Write(chartPkg)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func buildChartPackage(chartName string) []byte {
	chartYAML := fmt.Sprintf("apiVersion: v2\nname: %s\nversion: 1.0.0\n", chartName)

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	_ = tw.WriteHeader(&tar.Header{
		Name: chartName + "/Chart.yaml",
		Mode: 0o644,
		Size: int64(len(chartYAML)),
	})
	_, _ = tw.Write([]byte(chartYAML))
	_ = tw.Close()
	_ = gw.Close()
	return buf.Bytes()
}
