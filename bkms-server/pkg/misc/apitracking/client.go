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

// Package apitracking 为 API 请求输出事件日志，设计见 design_notes/api_tracking.md。
package apitracking

import (
	"cmp"
	"net/http"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
)

const (
	// HeaderDeviceID 设备 ID 请求头
	HeaderDeviceID = "X-Bkms-Device-Id"

	// VersionDev 源码构建
	VersionDev = "dev"
	// VersionInvalid 版本号非法
	VersionInvalid = "invalid"
	// VersionLegacy v1.0.1、v1.0.2，未声明 UA
	VersionLegacy = "<1.0.3"
	// DeviceIDInvalid 设备 ID 格式非法
	DeviceIDInvalid = "invalid"

	cliUserAgentPrefix   = "bkms-cli/"
	restyUserAgentPrefix = "go-resty/"
	// browserUserAgentMarker 主流浏览器 UA 都包含该标记
	browserUserAgentMarker = "Mozilla/"
	// maxVersionLen 版本号最大长度
	maxVersionLen = 64
)

// 客户端类型，按 User-Agent 区分
const (
	// ClientCLI bkms-cli
	ClientCLI = "cli"
	// ClientWeb 浏览器
	ClientWeb = "web"
	// ClientOther 脚本、服务等其他调用方
	ClientOther = "other"
)

// maxUserAgentLen UA 最大长度
const maxUserAgentLen = 512

var (
	// platformPattern 匹配 "(<os>/<arch>)"
	platformPattern = regexp.MustCompile(`^\(([a-z0-9_]+)/([a-z0-9_]+)\)$`)
	// deviceIDPattern 匹配 HMAC-SHA256 十六进制串
	deviceIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// CLI bkms-cli 客户端信息
type CLI struct {
	// Version 版本号，或 VersionDev、VersionInvalid、VersionLegacy
	Version string
	// OS 操作系统，旧版为空
	OS string
	// Arch CPU 架构，旧版为空
	Arch string
	// DeviceID 设备 ID，未上报为空，非法为 DeviceIDInvalid
	DeviceID string
}

// IsVersionBelow 判断该 CLI 是否低于指定核心版本（major.minor.patch，忽略 prerelease/build 后缀）。
//   - VersionLegacy（<1.0.3）仅当目标版本 >= 1.0.3 时返回 true；
//   - VersionDev、VersionInvalid 或空字符串一律返回 false，避免误判源码开发版与非法 UA。
func (c CLI) IsVersionBelow(major, minor, patch uint64) bool {
	if c.Version == VersionLegacy {
		return compareCoreVersion(1, 0, 3, major, minor, patch) <= 0
	}
	if c.Version == "" || c.Version == VersionDev || c.Version == VersionInvalid {
		return false
	}
	v, err := semver.StrictNewVersion(c.Version)
	if err != nil {
		return false
	}
	return compareCoreVersion(v.Major(), v.Minor(), v.Patch(), major, minor, patch) < 0
}

func compareCoreVersion(aMaj, aMin, aPat, bMaj, bMin, bPat uint64) int {
	if d := cmp.Compare(aMaj, bMaj); d != 0 {
		return d
	}
	if d := cmp.Compare(aMin, bMin); d != 0 {
		return d
	}
	return cmp.Compare(aPat, bPat)
}

// IdentifyCLI 识别 bkms-cli 请求。v1.0.1、v1.0.2 按 resty 默认 UA + Bearer 认证识别。
func IdentifyCLI(r *http.Request) (CLI, bool) {
	var client CLI
	ua := r.UserAgent()
	switch {
	case strings.HasPrefix(ua, cliUserAgentPrefix):
		client = parseCLIUserAgent(strings.TrimPrefix(ua, cliUserAgentPrefix))
	case strings.HasPrefix(ua, restyUserAgentPrefix) && hasBearerToken(r):
		client = CLI{Version: VersionLegacy}
	default:
		return CLI{}, false
	}
	client.DeviceID = normalizeDeviceID(r.Header.Get(HeaderDeviceID))
	return client, true
}

// parseCLIUserAgent 解析 "1.0.7 (linux/amd64)"
func parseCLIUserAgent(s string) CLI {
	version, platform, _ := strings.Cut(s, " ")
	client := CLI{Version: normalizeVersion(version)}
	if m := platformPattern.FindStringSubmatch(platform); m != nil {
		client.OS, client.Arch = m[1], m[2]
	}
	return client
}

func normalizeVersion(version string) string {
	if version == VersionDev {
		return VersionDev
	}
	if len(version) > maxVersionLen {
		return VersionInvalid
	}
	if _, err := semver.StrictNewVersion(version); err != nil {
		return VersionInvalid
	}
	return version
}

func normalizeDeviceID(deviceID string) string {
	if deviceID == "" {
		return ""
	}
	if !deviceIDPattern.MatchString(deviceID) {
		return DeviceIDInvalid
	}
	return deviceID
}

func hasBearerToken(r *http.Request) bool {
	parts := strings.Fields(r.Header.Get("Authorization"))
	return len(parts) == 2 && parts[0] == "Bearer"
}

// resolveClient 识别请求客户端类型（cli / web / other）及 bkms-cli 元信息。
func resolveClient(r *http.Request) (string, CLI) {
	if cli, isCLI := IdentifyCLI(r); isCLI {
		return ClientCLI, cli
	}
	return clientType(r.UserAgent()), CLI{}
}

// clientType 按 User-Agent 区分非 CLI 客户端：浏览器为 web，其余为 other。
func clientType(userAgent string) string {
	if strings.Contains(userAgent, browserUserAgentMarker) {
		return ClientWeb
	}
	return ClientOther
}
