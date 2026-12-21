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

package bsonx_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/bsonx"
)

var _ = Describe("ObjectIDHex", func() {
	It("returns empty string for nil or zero ObjectID and hex for non-zero", func() {
		Expect(bsonx.ObjectIDHex(nil)).To(BeEmpty())

		zero := bson.NilObjectID
		Expect(bsonx.ObjectIDHex(&zero)).To(BeEmpty())

		id := bson.NewObjectID()
		Expect(bsonx.ObjectIDHex(&id)).To(Equal(id.Hex()))
	})
})
