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

package helm

import (
	"bytes"
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/getter"
	"helm.sh/helm/v3/pkg/repo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
)

const repoDialTimeout = 10 * time.Second

var (
	// ErrChartNotFound 仓库中不存在指定的 Chart 或版本
	ErrChartNotFound = errors.New("chart or chart version not found")

	errAddressNotAllowed = errors.New("address not allowed")
)

// 拉取 Helm 仓库专用的 Transport：不走代理，建连前按解析出的 IP 校验出网策略，
// 重定向、index.yaml 里指向其它主机的 chart 地址同样会经过这里
var (
	repoTransport         = newRepoTransport(false)
	insecureRepoTransport = newRepoTransport(true)
)

// ValidateRepoURL 在写入阶段校验 Helm 仓库地址：仅允许 http / https；主机为 IP 时按出网策略校验。
// 拉取时不再调用：scheme 由 repoGetters 限制，IP 在建连时统一校验（含域名解析结果）。
func ValidateRepoURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return errors.Wrap(err, "parsing repo url")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.Wrapf(errAddressNotAllowed, "unsupported scheme %q", u.Scheme)
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil {
		return checkIP(u.Hostname(), ip)
	}
	return nil
}

// FetchIndex 下载并解析 Helm 仓库的 index.yaml。
// 拉取失败的原因只记录日志，返回固定文案，避免把目标地址、连接错误和上游状态码回显给用户。
func FetchIndex(ctx context.Context, repoURL, username, password string) (*repo.IndexFile, error) {
	chartRepo, err := repo.NewChartRepository(
		&repo.Entry{URL: repoURL, Username: username, Password: password}, repoGetters(repoURL),
	)
	if err != nil {
		return nil, errors.Wrap(err, "creating chart repository")
	}
	// 每次使用独立的缓存目录，避免并发请求互相覆盖同名 index 文件
	chartRepo.CachePath, err = os.MkdirTemp("", "helm-repo-index-*")
	if err != nil {
		return nil, errors.Wrap(err, "creating index cache dir")
	}
	defer os.RemoveAll(chartRepo.CachePath)

	indexPath, err := chartRepo.DownloadIndexFile()
	if err != nil {
		return nil, redactFetchErr(ctx, err)
	}
	index, err := repo.LoadIndexFile(indexPath)
	if err != nil {
		return nil, errors.Wrap(err, "loading helm repo index file")
	}
	return index, nil
}

// PullChart 下载指定版本的 Chart 并解压到 dest（应为空目录），返回解压后的 Chart 目录。
// 目录名取自 Chart.yaml 而不是仓库可控的 index 条目名，解压时防止路径穿越。
func PullChart(
	ctx context.Context,
	dest, repoURL, username, password, chartName, version string,
) (string, error) {
	index, err := FetchIndex(ctx, repoURL, username, password)
	if err != nil {
		return "", errors.Wrap(err, "fetching repo index")
	}
	cv, err := index.Get(chartName, version)
	if err != nil {
		return "", errors.Wrapf(ErrChartNotFound, "chart %s version %s: %v", chartName, version, err)
	}
	if len(cv.URLs) == 0 {
		return "", errors.Errorf("chart %s version %s has no download url", chartName, version)
	}
	chartURL, err := repo.ResolveReferenceURL(repoURL, cv.URLs[0])
	if err != nil {
		return "", errors.Wrap(err, "resolving chart download url")
	}

	u, err := url.Parse(chartURL)
	if err != nil {
		return "", errors.Wrap(err, "parsing chart download url")
	}
	g, err := repoGetters(repoURL).ByScheme(u.Scheme)
	if err != nil {
		return "", redactFetchErr(ctx, err)
	}
	// WithURL 指定仓库地址，Helm 只在下载地址与仓库同源时才携带账号密码
	data, err := g.Get(chartURL, getter.WithURL(repoURL), getter.WithBasicAuth(username, password))
	if err != nil {
		return "", redactFetchErr(ctx, err)
	}
	if err = chartutil.Expand(dest, bytes.NewReader(data.Bytes())); err != nil {
		return "", errors.Wrap(err, "expanding chart archive")
	}

	entries, err := os.ReadDir(dest)
	if err != nil {
		return "", errors.Wrap(err, "reading expanded chart dir")
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		return "", errors.New("invalid chart archive: expected a single chart directory")
	}
	return filepath.Join(dest, entries[0].Name()), nil
}

// redactFetchErr 记录真实原因，返回不含目标细节的固定文案（原因不再向上传递，因此在此记录日志）
func redactFetchErr(ctx context.Context, err error) error {
	log.Errorf(ctx, "fetch from helm repository failed: %v", err)
	return errors.New("fetch from helm repository failed, please check the repository address and credentials")
}

// repoGetters 返回拉取 Helm 仓库用的 getter，仅支持 http / https；
// 只有配置在 insecureSkipTLSVerifyHosts 中的仓库主机才跳过 TLS 证书校验。
func repoGetters(repoURL string) getter.Providers {
	transport := repoTransport
	u, err := url.Parse(repoURL)
	if err == nil && containsHost(config.G.Helm.RepoFetch.InsecureSkipTLSVerifyHosts, u.Hostname()) {
		transport = insecureRepoTransport
	}
	return getter.Providers{{
		Schemes: []string{"http", "https"},
		New: func(opts ...getter.Option) (getter.Getter, error) {
			return getter.NewHTTPGetter(append(opts, getter.WithTransport(transport))...)
		},
	}}
}

func newRepoTransport(insecureSkipVerify bool) *http.Transport {
	return &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, errors.Wrapf(err, "splitting host and port from %s", addr)
			}
			dialer := net.Dialer{
				Timeout: repoDialTimeout,
				Control: func(_, address string, _ syscall.RawConn) error {
					ap, err := netip.ParseAddrPort(address)
					if err != nil {
						return errors.Wrapf(err, "parsing dial address %s", address)
					}
					return checkIP(host, ap.Addr())
				},
			}
			return dialer.DialContext(ctx, network, addr)
		},
		TLSHandshakeTimeout: repoDialTimeout,
		// 与 Helm 默认 Transport 一致，避免 .tgz 被透明解压
		DisableCompression: true,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // 仅用于显式配置的自签证书仓库主机
		},
	}
}

// checkIP 校验 host 解析出的 ip 是否允许访问：
// 环回、私网和 deniedCIDRs 中的地址只对 allowedInternalHosts 及平台自身的仓库主机放行；
// 链路本地（如云厂商元数据地址）、未指定等非全局单播地址一律拒绝。
func checkIP(host string, ip netip.Addr) error {
	ip = ip.Unmap()
	cfg := config.G
	isInternal := ip.IsLoopback() || ip.IsPrivate() ||
		lo.ContainsBy(cfg.Helm.RepoFetch.DeniedCIDRs, func(cidr string) bool {
			prefix, err := netip.ParsePrefix(cidr)
			return err == nil && prefix.Contains(ip)
		})
	if isInternal {
		if containsHost(allowedInternalHosts(cfg), host) {
			return nil
		}
		return errors.Wrapf(errAddressNotAllowed, "internal ip %s of host %s", ip, host)
	}
	if !ip.IsGlobalUnicast() {
		return errors.Wrapf(errAddressNotAllowed, "non-global-unicast ip %s of host %s", ip, host)
	}
	return nil
}

// allowedInternalHosts 允许访问内网地址的仓库主机：配置的白名单，加上平台内置仓库与集群组件仓库的主机
func allowedInternalHosts(cfg *config.Config) []string {
	hosts := slices.Clone(cfg.Helm.RepoFetch.AllowedInternalHosts)
	// 模板里的 %s 不是合法的 URL 转义，需先填充再解析
	builtinRepoURL, _ := cfg.Helm.GenBuiltinRepoURL("_")
	for _, rawURL := range []string{builtinRepoURL, cfg.ClusterAddons.HelmRepoURL} {
		if u, err := url.Parse(rawURL); err == nil && u.Hostname() != "" {
			hosts = append(hosts, u.Hostname())
		}
	}
	return hosts
}

func containsHost(hosts []string, host string) bool {
	return lo.ContainsBy(hosts, func(h string) bool { return strings.EqualFold(h, host) })
}
