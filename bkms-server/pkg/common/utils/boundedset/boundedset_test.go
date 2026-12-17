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

package boundedset_test

import (
	"fmt"
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/boundedset"
)

var _ = Describe("BoundedSet", func() {
	It("admits distinct items up to capacity and rejects new ones while keeping existing items allowed", func() {
		s := boundedset.New[string](3)
		Expect(s.Cap()).To(Equal(3))
		Expect(s.Len()).To(Equal(0))

		Expect(s.Allow("a")).To(BeTrue())
		Expect(s.Allow("b")).To(BeTrue())
		// 重复元素不应额外占用容量
		Expect(s.Allow("a")).To(BeTrue())
		Expect(s.Len()).To(Equal(2))

		Expect(s.Allow("c")).To(BeTrue())
		Expect(s.Len()).To(Equal(3))

		// 满容后新元素被拒绝，但已接纳元素仍返回 true
		Expect(s.Allow("d")).To(BeFalse())
		Expect(s.Allow("e")).To(BeFalse())
		Expect(s.Len()).To(Equal(3))

		Expect(s.Allow("a")).To(BeTrue())
		Expect(s.Allow("b")).To(BeTrue())
		Expect(s.Allow("c")).To(BeTrue())
	})

	It("handles non-positive capacity and nil receiver safely", func() {
		zero := boundedset.New[string](0)
		Expect(zero.Cap()).To(Equal(0))
		Expect(zero.Allow("a")).To(BeFalse())
		Expect(zero.Len()).To(Equal(0))

		neg := boundedset.New[int](-5)
		Expect(neg.Cap()).To(Equal(0))
		Expect(neg.Allow(1)).To(BeFalse())

		var nilSet *boundedset.BoundedSet[string]
		Expect(nilSet.Cap()).To(Equal(0))
		Expect(nilSet.Len()).To(Equal(0))
		Expect(nilSet.Allow("a")).To(BeFalse())
	})

	It("never exceeds capacity under concurrent writes", func() {
		const (
			capacity   = 64
			goroutines = 16
			perWorker  = 200
		)
		s := boundedset.New[string](capacity)

		var wg sync.WaitGroup
		wg.Add(goroutines)
		for g := range goroutines {
			go func(workerID int) {
				defer wg.Done()
				for i := range perWorker {
					s.Allow(fmt.Sprintf("w%d-k%d", workerID, i))
				}
			}(g)
		}
		wg.Wait()

		Expect(s.Len()).To(Equal(capacity))
	})
})
