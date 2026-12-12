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

package redis

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	bkmscache "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/cache"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/redis"
)

var _ = Describe("Cache", func() {
	var (
		ctx    context.Context
		cache  *Cache
		expiry = time.Minute
	)

	BeforeEach(func() {
		ctx = context.Background()
		redis.InitClientForTest()
		cache = NewCache("test-cache")
	})

	Describe("Get", func() {
		Context("when the key exists", func() {
			It("should return the value", func() {
				key := bkmscache.NewStringKey(stringx.Random(10))
				val := stringx.Random(10)
				err := cache.Set(ctx, key, val, expiry)
				Expect(err).NotTo(HaveOccurred())

				var result string
				err = cache.Get(ctx, key, &result)
				Expect(err).NotTo(HaveOccurred())
				Expect(result).To(Equal(val))
			})
		})

		Context("when the key does not exist", func() {
			It("should return an error", func() {
				var result string
				key := bkmscache.NewStringKey("non-exist-key")
				err := cache.Get(ctx, key, &result)
				Expect(err).To(HaveOccurred())
			})
		})
	})

	Describe("Set", func() {
		It("should store the value with the specified key", func() {
			key := bkmscache.NewStringKey(stringx.Random(10))
			val := stringx.Random(10)

			err := cache.Set(ctx, key, "aba", expiry)
			Expect(err).NotTo(HaveOccurred())

			err = cache.Set(ctx, key, val, expiry)
			Expect(err).NotTo(HaveOccurred())

			var result string
			err = cache.Get(ctx, key, &result)
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(Equal(val))
		})
	})

	Describe("Exists", func() {
		Context("when the key exists", func() {
			It("should return true", func() {
				key := bkmscache.NewStringKey(stringx.Random(10))
				val := stringx.Random(10)

				err := cache.Set(ctx, key, val, expiry)
				Expect(err).NotTo(HaveOccurred())

				exists := cache.Exists(ctx, key)
				Expect(exists).To(BeTrue())
			})
		})

		Context("when the key does not exist", func() {
			It("should return false", func() {
				key := bkmscache.NewStringKey("non-exist-key")
				exists := cache.Exists(ctx, key)
				Expect(exists).To(BeFalse())
			})
		})
	})

	Describe("Delete", func() {
		It("should remove the key from the cache", func() {
			key := bkmscache.NewStringKey(stringx.Random(10))
			val := stringx.Random(10)

			err := cache.Set(ctx, key, val, expiry)
			Expect(err).NotTo(HaveOccurred())

			err = cache.Delete(ctx, key)
			Expect(err).NotTo(HaveOccurred())

			exists := cache.Exists(ctx, key)
			Expect(exists).To(BeFalse())
		})
	})

	Describe("Once", func() {
		type samplePayload struct {
			Name string `json:"name"`
			Age  int    `json:"age"`
		}

		It("coalesces concurrent misses via singleflight and caches JSON payload", func() {
			jsonCache := NewCache("once-test", WithJSONCodec())
			rawKey := "concurrent-" + stringx.Random(8)
			key := bkmscache.NewStringKey(rawKey)

			var calls atomic.Int32
			// started 用于通知主线程首个请求已进入回源函数；release 用于人为阻塞回源，确保其余并发请求能进入 singleflight 排队
			started := make(chan struct{})
			release := make(chan struct{})

			const workers = 6
			results := make([]samplePayload, workers)
			errs := make([]error, workers)
			var wg sync.WaitGroup
			wg.Add(workers)
			for i := range workers {
				go func(idx int) {
					defer wg.Done()
					errs[idx] = jsonCache.Once(
						ctx,
						key,
						&results[idx],
						expiry,
						func(_ context.Context) (any, error) {
							// 仅首次进入时关闭 started 并阻塞等待放行；若并发合并失效导致多次进入，可避免重复 close panic 并由下方断言暴露真实调用次数
							if calls.Add(1) == 1 {
								close(started)
								<-release
							}
							return samplePayload{Name: "alice", Age: 30}, nil
						},
					)
				}(i)
			}

			<-started
			// 等待其余并发请求进入 singleflight 排队
			time.Sleep(20 * time.Millisecond)
			close(release)
			wg.Wait()

			Expect(calls.Load()).To(Equal(int32(1)))
			for i := range workers {
				Expect(errs[i]).NotTo(HaveOccurred())
				Expect(results[i]).To(Equal(samplePayload{Name: "alice", Age: 30}))
			}

			// 验证写入 Redis 的值采用可读 JSON，且后续读取直接命中缓存
			raw, err := redis.Client().Get(ctx, "bkms-srv:once-test:"+rawKey).Result()
			Expect(err).NotTo(HaveOccurred())
			Expect(raw).To(MatchJSON(`{"name":"alice","age":30}`))

			var cached samplePayload
			err = jsonCache.Once(ctx, key, &cached, expiry, func(_ context.Context) (any, error) {
				calls.Add(1)
				return samplePayload{Name: "bob", Age: 40}, nil
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(cached).To(Equal(samplePayload{Name: "alice", Age: 30}))
			Expect(calls.Load()).To(Equal(int32(1)))
		})
	})
})
