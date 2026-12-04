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

package polaris

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	polarisadapter "github.com/TencentBlueKing/blueking-service-governance/libs/bkms-adapter/polaris"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

// fakeConsumer 记录创建参数与关闭状态的消费端
type fakeConsumer struct {
	joinPoint string
	addresses []string
	queryErr  error
	closed    atomic.Bool
}

func (c *fakeConsumer) GetInstances(_ context.Context, _, _ string) ([]*Instance, error) {
	if c.queryErr != nil {
		return nil, c.queryErr
	}
	// 用元数据标记实例来自哪个消费端
	return []*Instance{{IP: "127.0.0.1", Port: 8080, Metadata: map[string]string{"address": c.addresses[0]}}}, nil
}

func (c *fakeConsumer) Close() error {
	c.closed.Store(true)
	return nil
}

// fakeFactory 统计创建次数的消费端工厂
type fakeFactory struct {
	mu        sync.Mutex
	created   []*fakeConsumer
	createErr error
	delay     time.Duration
}

func (f *fakeFactory) newConsumer(
	_ context.Context,
	joinPoint string,
	addresses []string,
) (polarisadapter.Consumer, error) {
	time.Sleep(f.delay)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return nil, f.createErr
	}
	c := &fakeConsumer{joinPoint: joinPoint, addresses: addresses}
	f.created = append(f.created, c)
	return c, nil
}

func (f *fakeFactory) createdCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.created)
}

// fakeClock 手动推进的时钟，不提供 tick，过期清理由测试调用 CleanUp 触发
type fakeClock struct {
	nanos atomic.Int64
}

func (c *fakeClock) NowNano() int64 { return c.nanos.Load() }

func (c *fakeClock) Tick(time.Duration) <-chan time.Time { return nil }

func (c *fakeClock) advance(d time.Duration) { c.nanos.Add(int64(d)) }

var _ = Describe("Endpoint", func() {
	It("ignores the address order and the name in the cache key", func() {
		a := Endpoint{Name: "a", Addresses: []string{"10.0.0.1:8091", "10.0.0.2:8091"}}
		b := Endpoint{Name: "b", Addresses: []string{"10.0.0.2:8091", "10.0.0.1:8091"}}
		Expect(a.cacheKey()).To(Equal(b.cacheKey()))
		// 排序不能修改调用方的地址列表
		Expect(b.Addresses).To(Equal([]string{"10.0.0.2:8091", "10.0.0.1:8091"}))
	})

	It("distinguishes join points and addresses in the cache key", func() {
		base := Endpoint{Addresses: []string{"10.0.0.1:8091"}}
		Expect(base.cacheKey()).NotTo(Equal(Endpoint{JoinPoint: "default", Addresses: base.Addresses}.cacheKey()))
		Expect(base.cacheKey()).NotTo(Equal(Endpoint{Addresses: []string{"10.0.0.2:8091"}}.cacheKey()))
	})
})

var _ = Describe("consumerPool", func() {
	var (
		ctx     context.Context
		factory *fakeFactory
		pool    *consumerPool
		clock   *fakeClock
	)

	endpointA := Endpoint{Name: "ap-a", Addresses: []string{"10.0.0.1:8091"}}
	endpointB := Endpoint{Name: "ap-b", Addresses: []string{"10.0.1.1:8091"}}

	BeforeEach(func() {
		ctx = context.Background()
		factory = &fakeFactory{}
		clock = &fakeClock{}
		clock.nanos.Store(time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC).UnixNano())
		// 删除回调在调用方协程上同步执行，CleanUp 返回时消费端已关闭
		pool = newConsumerPoolWith(factory.newConsumer, &consumerCacheOptions{
			Clock:    clock,
			Executor: func(fn func()) { fn() },
		})
		DeferCleanup(pool.cache.StopAllGoroutines)
	})

	It("reuses the consumer of the same endpoint and creates one per endpoint", func() {
		a1, err := pool.get(ctx, endpointA)
		Expect(err).NotTo(HaveOccurred())
		a2, err := pool.get(ctx, Endpoint{Name: "renamed", Addresses: endpointA.Addresses})
		Expect(err).NotTo(HaveOccurred())
		b, err := pool.get(ctx, endpointB)
		Expect(err).NotTo(HaveOccurred())

		Expect(a2).To(BeIdenticalTo(a1))
		Expect(b).NotTo(BeIdenticalTo(a1))
		Expect(b.(*fakeConsumer).addresses).To(Equal(endpointB.Addresses))
		Expect(factory.createdCount()).To(Equal(2))
	})

	It("creates only one consumer for concurrent first requests of the same endpoint", func() {
		factory.delay = 50 * time.Millisecond

		var wg sync.WaitGroup
		consumers := make([]polarisadapter.Consumer, 100)
		errs := make([]error, 100)
		for i := range 100 {
			wg.Go(func() {
				consumers[i], errs[i] = pool.get(ctx, endpointA)
			})
		}
		wg.Wait()

		Expect(errs).To(HaveEach(BeNil()))
		Expect(consumers).To(HaveEach(BeIdenticalTo(consumers[0])))
		Expect(factory.createdCount()).To(Equal(1))
	})

	It("does not cache a failed creation and retries next time", func() {
		factory.createErr = errors.New("boom")
		_, err := pool.get(ctx, endpointA)
		Expect(err).To(MatchError(ContainSubstring("boom")))
		_, cached := pool.cache.GetIfPresent(endpointA.cacheKey())
		Expect(cached).To(BeFalse())

		factory.createErr = nil
		_, err = pool.get(ctx, endpointA)
		Expect(err).NotTo(HaveOccurred())
		Expect(factory.createdCount()).To(Equal(1))
	})

	It("closes and removes consumers idle for longer than the TTL", func() {
		a, err := pool.get(ctx, endpointA)
		Expect(err).NotTo(HaveOccurred())
		b, err := pool.get(ctx, endpointB)
		Expect(err).NotTo(HaveOccurred())

		clock.advance(20 * time.Minute)
		_, err = pool.get(ctx, endpointB)
		Expect(err).NotTo(HaveOccurred())

		clock.advance(11 * time.Minute)
		pool.cache.CleanUp()
		Expect(a.(*fakeConsumer).closed.Load()).To(BeTrue())
		Expect(b.(*fakeConsumer).closed.Load()).To(BeFalse())
		Expect(pool.cache.EstimatedSize()).To(Equal(1))

		// 被清理的接入点再次使用时重新创建
		a2, err := pool.get(ctx, endpointA)
		Expect(err).NotTo(HaveOccurred())
		Expect(a2).NotTo(BeIdenticalTo(a))
		Expect(factory.createdCount()).To(Equal(3))
	})
})

var _ = Describe("GetInstances", func() {
	It("names the access point in errors without affecting other access points", func() {
		mockey.PatchConvey("query instances on two access points", GinkgoT(), func() {
			unreachable := Endpoint{Name: "unreachable-ap", Addresses: []string{"10.9.9.1:8091"}}
			healthy := Endpoint{Name: "healthy-ap", Addresses: []string{"10.9.9.2:8091"}}
			mockey.Mock(polarisadapter.NewConsumer).To(
				func(_ context.Context, joinPoint string, addresses []string) (polarisadapter.Consumer, error) {
					c := &fakeConsumer{joinPoint: joinPoint, addresses: addresses}
					if addresses[0] == unreachable.Addresses[0] {
						c.queryErr = errors.New("connection refused")
					}
					return c, nil
				},
			).Build()

			_, err := GetInstances(context.Background(), unreachable, "Production", "svc")
			Expect(err).To(MatchError(And(ContainSubstring("unreachable-ap"), ContainSubstring("connection refused"))))

			instances, err := GetInstances(context.Background(), healthy, "Production", "svc")
			Expect(err).NotTo(HaveOccurred())
			Expect(instances).To(HaveLen(1))
			Expect(instances[0].Metadata["address"]).To(Equal("10.9.9.2:8091"))
		})
	})

	It("rejects an empty service", func() {
		_, err := GetInstances(context.Background(), Endpoint{Name: "ap"}, "", "svc")
		Expect(err).To(HaveOccurred())
	})
})
