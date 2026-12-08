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

package serializer_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit/serializer"
)

var _ = Describe("Audit enum display names", func() {
	en := i18n.WithLang(context.Background(), i18n.LangEN)
	zh := i18n.WithLang(context.Background(), i18n.LangZH)

	It("translates every filterable enum value", func() {
		for _, t := range audit.AllOperationTypes {
			Expect(serializer.OperationTypeDisplayName(zh, t)).NotTo(Equal(string(t)))
		}
		for _, t := range audit.AllResourceTypes {
			Expect(serializer.ResourceTypeDisplayName(zh, t)).NotTo(Equal(string(t)))
		}
		for _, r := range audit.AllOperationResults {
			Expect(serializer.ResultDisplayName(zh, r)).NotTo(Equal(string(r)))
		}
	})

	It("follows the ctx language", func() {
		Expect(serializer.OperationTypeDisplayName(en, audit.OperationTypeDeploy)).To(Equal("Deploy"))
		Expect(serializer.OperationTypeDisplayName(zh, audit.OperationTypeDeploy)).To(Equal("部署"))
		Expect(serializer.ResourceTypeDisplayName(zh, audit.ResourceTypeApp)).To(Equal("应用"))
		Expect(serializer.AttributeDisplayName(zh, audit.AttributePortForward)).To(Equal("端口转发"))
		Expect(serializer.AttributeDisplayName(zh, audit.AttributeAppConfigFile)).To(Equal("配置文件"))
		Expect(serializer.ResultDisplayName(zh, audit.ResultSuccess)).To(Equal("成功"))
	})

	It("keeps proper nouns and unknown values as is", func() {
		Expect(serializer.AttributeDisplayName(zh, audit.AttributeWebConsole)).To(Equal("WebConsole"))
		Expect(serializer.AttributeDisplayName(zh, audit.Attribute("custom"))).To(Equal("custom"))
		Expect(serializer.OperationTypeDisplayName(zh, audit.OperationType(""))).To(BeEmpty())
	})
})
