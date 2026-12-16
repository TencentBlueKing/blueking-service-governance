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

package apitracking

import (
	"net/http"
	"net/http/httptest"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("IdentifyCLI", func() {
	deviceID := strings.Repeat("ab", 32)

	newRequest := func(userAgent, authorization, device string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("User-Agent", userAgent)
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		if device != "" {
			req.Header.Set(HeaderDeviceID, device)
		}
		return req
	}

	DescribeTable("identifies bkms-cli requests",
		func(userAgent, authorization, device string, expected CLI) {
			client, ok := IdentifyCLI(newRequest(userAgent, authorization, device))
			Expect(ok).To(BeTrue())
			Expect(client).To(Equal(expected))
		},
		Entry("release version with platform and device id",
			"bkms-cli/1.0.7 (linux/amd64)", "Bearer t", deviceID,
			CLI{Version: "1.0.7", OS: "linux", Arch: "amd64", DeviceID: deviceID}),
		Entry("pre-release version",
			"bkms-cli/1.1.0-rc.1 (darwin/arm64)", "", "",
			CLI{Version: "1.1.0-rc.1", OS: "darwin", Arch: "arm64"}),
		Entry("development build",
			"bkms-cli/dev (windows/amd64)", "", "",
			CLI{Version: VersionDev, OS: "windows", Arch: "amd64"}),
		Entry("invalid version",
			"bkms-cli/v1.0 (linux/amd64)", "", "",
			CLI{Version: VersionInvalid, OS: "linux", Arch: "amd64"}),
		Entry("too long version",
			"bkms-cli/1.0.0-"+strings.Repeat("a", 64), "", "",
			CLI{Version: VersionInvalid}),
		Entry("malformed platform",
			"bkms-cli/1.0.7 (Linux; x86_64)", "", "",
			CLI{Version: "1.0.7"}),
		Entry("invalid device id",
			"bkms-cli/1.0.7 (linux/amd64)", "", "not-a-device-id",
			CLI{Version: "1.0.7", OS: "linux", Arch: "amd64", DeviceID: DeviceIDInvalid}),
		Entry("uppercase device id",
			"bkms-cli/1.0.7 (linux/amd64)", "", strings.ToUpper(deviceID),
			CLI{Version: "1.0.7", OS: "linux", Arch: "amd64", DeviceID: DeviceIDInvalid}),
		Entry("legacy cli with resty default user agent and bearer token",
			"go-resty/2.17.0 (https://github.com/go-resty/resty)", "Bearer t", "",
			CLI{Version: VersionLegacy}),
	)

	DescribeTable("ignores other requests",
		func(userAgent, authorization string) {
			_, ok := IdentifyCLI(newRequest(userAgent, authorization, ""))
			Expect(ok).To(BeFalse())
		},
		Entry("browser", "Mozilla/5.0", ""),
		Entry("browser with bearer token", "Mozilla/5.0", "Bearer t"),
		Entry("resty without bearer token", "go-resty/2.17.0 (https://github.com/go-resty/resty)", ""),
		Entry("resty with non-bearer authorization", "go-resty/2.17.0", "Basic dXNlcjpwYXNz"),
		Entry("empty user agent", "", "Bearer t"),
	)
})

var _ = Describe("clientType", func() {
	DescribeTable(
		"classifies by user agent",
		func(userAgent, expected string) {
			Expect(clientType(userAgent)).To(Equal(expected))
		},
		Entry(
			"chrome",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/157.0.0.0",
			ClientWeb,
		),
		Entry("firefox", "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0", ClientWeb),
		Entry("curl", "curl/8.0", ClientOther),
		Entry("python requests", "python-requests/2.32", ClientOther),
		Entry("resty without bearer token", "go-resty/2.17.0 (https://github.com/go-resty/resty)", ClientOther),
		Entry("empty", "", ClientOther),
	)
})

var _ = Describe("CLI.IsVersionBelow", func() {
	DescribeTable("compares CLI version against 1.0.7",
		func(version string, expected bool) {
			Expect(CLI{Version: version}.IsVersionBelow(1, 0, 7)).To(Equal(expected))
		},
		Entry("legacy <1.0.3", VersionLegacy, true),
		Entry("0.9.9", "0.9.9", true),
		Entry("1.0.3", "1.0.3", true),
		Entry("1.0.6", "1.0.6", true),
		Entry("1.0.6 prerelease", "1.0.6-rc.1", true),
		Entry("1.0.7 prerelease already supports target release", "1.0.7-rc.1", false),
		Entry("1.0.7 exact", "1.0.7", false),
		Entry("1.0.8", "1.0.8", false),
		Entry("1.1.0", "1.1.0", false),
		Entry("2.0.0", "2.0.0", false),
		Entry("dev build", VersionDev, false),
		Entry("invalid version", VersionInvalid, false),
		Entry("empty version", "", false),
	)

	It("handles VersionLegacy boundary around 1.0.3", func() {
		legacy := CLI{Version: VersionLegacy}
		Expect(legacy.IsVersionBelow(1, 0, 2)).To(BeFalse())
		Expect(legacy.IsVersionBelow(1, 0, 3)).To(BeTrue())
		Expect(legacy.IsVersionBelow(1, 0, 7)).To(BeTrue())
	})
})
