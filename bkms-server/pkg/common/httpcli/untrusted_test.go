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
	"net/netip"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("AddressPolicy", func() {
	allowLoopback := AddressPolicy{Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}
	allowSubnet := AddressPolicy{DenyPrivate: true, Allow: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")}}

	DescribeTable("check",
		func(policy AddressPolicy, ip string, expected error) {
			err := policy.check(netip.MustParseAddr(ip))
			if expected == nil {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(MatchError(expected))
			}
		},
		Entry("loopback", AddressPolicy{}, "127.0.0.1", ErrForbiddenAddress),
		Entry("ipv4-mapped loopback", AddressPolicy{}, "::ffff:127.0.0.1", ErrForbiddenAddress),
		Entry("cloud metadata", AddressPolicy{}, "169.254.169.254", ErrForbiddenAddress),
		Entry("unspecified", AddressPolicy{}, "0.0.0.0", ErrForbiddenAddress),
		Entry("private by default", AddressPolicy{}, "10.0.0.1", nil),
		Entry("public", AddressPolicy{DenyPrivate: true}, "8.8.8.8", nil),
		Entry("private when denied", AddressPolicy{DenyPrivate: true}, "192.168.1.1", ErrPrivateAddress),
		Entry("ipv6 private when denied", AddressPolicy{DenyPrivate: true}, "fd00::1", ErrPrivateAddress),
		Entry("allowed overrides forbidden", allowLoopback, "127.0.0.2", nil),
		Entry("allowed overrides private", allowSubnet, "10.1.2.3", nil),
		Entry("outside the allowed prefix", allowSubnet, "10.2.0.1", ErrPrivateAddress),
	)
})
