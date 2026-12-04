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

package urlmask_test

import (
	"strings"
	"unicode/utf8"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/urlmask"
)

var _ = Describe("Query", func() {
	DescribeTable("masks sensitive values",
		func(raw, expected string) {
			Expect(urlmask.Query(raw)).To(Equal(expected))
		},
		Entry("empty", "", ""),
		Entry("no sensitive keys", "q=foo&page=1", "q=foo&page=1"),
		Entry("token and ticket", "access_token=a&bk_ticket=b", "access_token=***&bk_ticket=***"),
		Entry("secret, password and credential", "appSecret=a&Password=b&credential=c",
			"appSecret=***&Password=***&credential=***"),
		Entry("key as substring", "api_key=a&apiKey=b&key_id=c&keyword=d",
			"api_key=***&apiKey=***&key_id=***&keyword=***"),
		Entry("sentry terms", "Authorization=a&jwt=b&pwd=c&session_id=d&sid=e&csrf=f&xsrf_token=g&sso=h&saml=i",
			"Authorization=***&jwt=***&pwd=***&session_id=***&sid=***&csrf=***&xsrf_token=***&sso=***&saml=***"),
		Entry("repeated values", "token=a&token=b", "token=***&token=***"),
		Entry("keeps order and encoding", "z=1&q=a+b%20c&token=x&a=%E4%B8%AD", "z=1&q=a+b%20c&token=***&a=%E4%B8%AD"),
		Entry("escaped sensitive key", "access%5Ftoken=x", "access%5Ftoken=***"),
		Entry("empty values", "q=&token=", "q=&token=***"),
		Entry("key without value", "token&page=1", "token&page=1"),
		Entry("malformed values", "a=%zz&token=%zz", "a=%zz&token=***"),
		Entry("undecodable key", "access_t%zzken=x&page=1", "access_t%zzken=***&page=1"),
		Entry("semicolon in part", "page=1;token=x&q=1", "page=***&q=1"),
	)

	It("truncates long query", func() {
		Expect(urlmask.Query("q=" + strings.Repeat("a", 2000))).To(HaveLen(1024))
	})

	It("truncates multi-byte query without breaking utf-8", func() {
		masked := urlmask.Query("q=" + strings.Repeat("中", 400))
		Expect(len(masked)).To(BeNumerically("<=", 1024))
		Expect(utf8.ValidString(masked)).To(BeTrue())
	})
})

var _ = Describe("URL", func() {
	DescribeTable("masks query of url",
		func(raw, expected string) {
			Expect(urlmask.URL(raw)).To(Equal(expected))
		},
		Entry("empty", "", ""),
		Entry("without query", "https://bkms.example.com/apps", "https://bkms.example.com/apps"),
		Entry("with sensitive query", "https://bkms.example.com/apps?bk_token=x&tab=env",
			"https://bkms.example.com/apps?bk_token=***&tab=env"),
		Entry("strips user info and fragment", "https://alice:secret@bkms.example.com/apps?tab=env#token=x",
			"https://bkms.example.com/apps?tab=env"),
		Entry("malformed", "http://[::1", urlmask.Masked),
	)
})

var _ = Describe("TruncateUTF8", func() {
	It("truncates ascii to exact length", func() {
		Expect(urlmask.TruncateUTF8(strings.Repeat("a", 10), 5)).To(Equal("aaaaa"))
	})

	It("keeps string shorter than maxLen", func() {
		Expect(urlmask.TruncateUTF8("abc", 10)).To(Equal("abc"))
	})

	It("truncates multi-byte without breaking utf-8", func() {
		truncated := urlmask.TruncateUTF8(strings.Repeat("中", 400), 1024)
		Expect(len(truncated)).To(BeNumerically("<=", 1024))
		Expect(utf8.ValidString(truncated)).To(BeTrue())
	})
})
