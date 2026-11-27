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

package basicauth_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/basicauth"
)

var _ = Describe("mergeCredential", func() {
	saved := &basicauth.Credential{Username: "alice", Password: "secret"}

	DescribeTable(
		"merges the given credential with the saved one",
		func(saved *basicauth.Credential, username, password string, expected *basicauth.Credential) {
			merged, err := basicauth.MergeCredential(saved, username, password)
			Expect(err).NotTo(HaveOccurred())
			Expect(merged).To(Equal(expected))
		},
		Entry("anonymous when both are empty", nil, "", "", nil),
		Entry("clears the saved credential when both are empty", saved, "", "", nil),
		Entry("keeps the saved credential when the username is unchanged", saved, "alice", "", saved),
		Entry(
			"uses the given credential",
			nil,
			"bob",
			"pass",
			&basicauth.Credential{Username: "bob", Password: "pass"},
		),
		Entry(
			"replaces the saved credential",
			saved,
			"alice",
			"new",
			&basicauth.Credential{Username: "alice", Password: "new"},
		),
	)

	DescribeTable("rejects incomplete credentials",
		func(saved *basicauth.Credential, username, password string, expected error) {
			_, err := basicauth.MergeCredential(saved, username, password)
			Expect(err).To(MatchError(expected))
		},
		Entry("password without username", nil, "", "pass", basicauth.ErrUsernameRequired),
		Entry("username without password for the first time", nil, "alice", "", basicauth.ErrPasswordRequired),
		Entry("changed username without password", saved, "bob", "", basicauth.ErrPasswordRequired),
	)
})
