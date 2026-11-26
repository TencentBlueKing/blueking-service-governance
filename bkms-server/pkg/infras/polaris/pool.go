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
	"time"

	polarisadapter "github.com/TencentBlueKing/blueking-service-governance/libs/bkms-adapter/polaris"
	"github.com/pkg/errors"
	"golang.org/x/sync/singleflight"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
)

const (
	// maxConsumers 消费端数量上限，防止接入点配置异常时无限创建 SDK 上下文
	maxConsumers = 200
	// consumerIdleTTL 消费端超过该时长未使用即被关闭：接入点地址修改或删除后，旧的消费端不会再被引用
	consumerIdleTTL = 30 * time.Minute
	// consumerEvictInterval 清理空闲消费端的周期
	consumerEvictInterval = 5 * time.Minute
)

// ErrTooManyConsumers 消费端数量达到上限，拒绝新建
var ErrTooManyConsumers = errors.New("too many polaris consumers")

// consumerFactory 创建消费端，签名同 polarisadapter.NewConsumer
type consumerFactory func(ctx context.Context, joinPoint string, addresses []string) (polarisadapter.Consumer, error)

type pooledConsumer struct {
	consumer polarisadapter.Consumer
	lastUsed time.Time
}

// consumerPool 按接入点缓存消费端：懒加载、并发安全，同一缓存键并发首次请求只创建一个消费端，
// 创建失败不缓存，下次请求重试
type consumerPool struct {
	newConsumer consumerFactory
	maxSize     int
	idleTTL     time.Duration
	now         func() time.Time

	group   singleflight.Group
	mu      sync.Mutex
	entries map[string]*pooledConsumer
}

func newConsumerPool(newConsumer consumerFactory) *consumerPool {
	return &consumerPool{
		newConsumer: newConsumer,
		maxSize:     maxConsumers,
		idleTTL:     consumerIdleTTL,
		now:         time.Now,
		entries:     map[string]*pooledConsumer{},
	}
}

// get 返回接入点的消费端，未命中时创建并缓存
func (p *consumerPool) get(ctx context.Context, endpoint Endpoint) (polarisadapter.Consumer, error) {
	key := endpoint.cacheKey()
	if consumer, ok := p.lookup(key); ok {
		return consumer, nil
	}
	v, err, _ := p.group.Do(key, func() (any, error) {
		// 等待期间可能已有其他请求创建完成
		if consumer, ok := p.lookup(key); ok {
			return consumer, nil
		}
		if p.size() >= p.maxSize {
			return nil, errors.Wrapf(ErrTooManyConsumers, "limit %d", p.maxSize)
		}
		// 消费端由多个请求共用，不能因为首个请求被取消而创建失败
		consumer, err := p.newConsumer(context.WithoutCancel(ctx), endpoint.JoinPoint, endpoint.Addresses)
		if err != nil {
			return nil, errors.Wrapf(err, "create polaris consumer for %v", endpoint.Addresses)
		}
		return p.add(key, consumer)
	})
	if err != nil {
		return nil, err
	}
	return v.(polarisadapter.Consumer), nil
}

// lookup 查缓存，命中时刷新最近使用时间
func (p *consumerPool) lookup(key string) (polarisadapter.Consumer, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[key]
	if !ok {
		return nil, false
	}
	entry.lastUsed = p.now()
	return entry.consumer, true
}

// add 放入缓存。不同缓存键的消费端可以并发创建，因此放入时再检查一次上限，超限则关闭刚创建的消费端
func (p *consumerPool) add(key string, consumer polarisadapter.Consumer) (polarisadapter.Consumer, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.entries) >= p.maxSize {
		_ = consumer.Close()
		return nil, errors.Wrapf(ErrTooManyConsumers, "limit %d", p.maxSize)
	}
	p.entries[key] = &pooledConsumer{consumer: consumer, lastUsed: p.now()}
	return consumer, nil
}

func (p *consumerPool) size() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.entries)
}

// evictIdle 关闭并移除超过 idleTTL 未使用的消费端，返回移除的数量
func (p *consumerPool) evictIdle() int {
	deadline := p.now().Add(-p.idleTTL)
	var idle []polarisadapter.Consumer

	p.mu.Lock()
	for key, entry := range p.entries {
		if entry.lastUsed.Before(deadline) {
			idle = append(idle, entry.consumer)
			delete(p.entries, key)
		}
	}
	p.mu.Unlock()

	for _, consumer := range idle {
		if err := consumer.Close(); err != nil {
			log.WarnNoContextf("close idle polaris consumer: %v", err)
		}
	}
	return len(idle)
}

// evictLoop 定时清理空闲消费端，随进程常驻
func (p *consumerPool) evictLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		if n := p.evictIdle(); n > 0 {
			log.InfoNoContextf("evicted %d idle polaris consumers", n)
		}
	}
}
