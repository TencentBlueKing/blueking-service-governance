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

package i18n

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n/extract"
)

var _ = Describe("Translations in locale files", func() {
	It("should only translate messages referenced in source", func() {
		msgs, err := extract.Messages(filepath.Join("..", "..", ".."), "pkg", "cmd")
		Expect(err).NotTo(HaveOccurred())

		referenced := make(map[string]bool, len(msgs))
		for _, m := range msgs {
			referenced[m.ID] = true
		}
		for msgid := range messages.msgids {
			Expect(referenced).To(HaveKey(msgid),
				"msgid %q in locale files is no longer referenced in source, remove it or run `make i18n`", msgid)
		}
	})

	It("should translate every message referenced in source", func() {
		msgs, err := extract.Messages(filepath.Join("..", "..", ".."), "pkg", "cmd")
		Expect(err).NotTo(HaveOccurred())

		for _, lang := range supportedLangs {
			if lang == SourceLang {
				continue
			}
			for _, m := range msgs {
				Expect(messages.entries[lang]).To(HaveKey(m.ID),
					"msgid %q has no %s translation, run `make i18n` and fill in the msgstr", m.ID, lang)
			}
		}
	})
})
