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

package httpcli

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"syscall"

	"github.com/pkg/errors"
)

var (
	// ErrForbiddenAddress 目标是回环、链路本地等地址，见 AddressPolicy
	ErrForbiddenAddress = errors.New("loopback, link-local, unspecified and multicast addresses are not allowed")
	// ErrPrivateAddress 目标是内网私有地址，见 AddressPolicy.DenyPrivate
	ErrPrivateAddress = errors.New("private addresses are not allowed")
)

// AddressPolicy 访问用户填写的地址时允许连接的目标 IP。
//
// 零值拒绝回环、链路本地（169.254.0.0/16 含云元数据地址、fe80::/10）、未指定与组播地址，放行内网私有地址
type AddressPolicy struct {
	// DenyPrivate 同时拒绝内网私有地址（10.0.0.0/8、172.16.0.0/12、192.168.0.0/16、fc00::/7）
	DenyPrivate bool
	// Allow 命中的地址直接放行，优先于其他规则。
	// 只支持 IP 段：按域名放行时，域名可以被解析到任意地址
	Allow []netip.Prefix
}

// check 检查目标 IP 是否允许连接
func (p AddressPolicy) check(ip netip.Addr) error {
	ip = ip.Unmap()
	if slices.ContainsFunc(p.Allow, func(prefix netip.Prefix) bool { return prefix.Contains(ip) }) {
		return nil
	}
	if !ip.IsValid() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() {
		return ErrForbiddenAddress
	}
	if p.DenyPrivate && ip.IsPrivate() {
		return ErrPrivateAddress
	}
	return nil
}

// NewUntrustedClient 访问用户填写地址（如自建北极星）的 HTTP 客户端，超时由调用方的 ctx 或 Client.Timeout 控制。
//
// 不跟随重定向：重定向可以把请求引到任意主机、端口与路径，Go 还会把鉴权请求头带到重定向后的主机；
// 收到 3xx 时按非预期响应处理。
// 建立连接前按 policy 检查解析后的 IP，域名解析到不允许的地址同样拒绝
func NewUntrustedClient(policy AddressPolicy) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// 必须直连：经过代理时，检查的是代理的地址
	transport.Proxy = nil
	// address 是解析后的 ip:port
	checkAddress := func(_, address string, _ syscall.RawConn) error {
		addrPort, err := netip.ParseAddrPort(address)
		if err != nil {
			return errors.Wrapf(err, "parse dial address %q", address)
		}
		return policy.check(addrPort.Addr())
	}
	transport.DialContext = (&net.Dialer{Control: checkAddress}).DialContext
	return &http.Client{
		Transport: NewTransportWith(transport),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
