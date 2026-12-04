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
	"time"

	polarisadapter "github.com/TencentBlueKing/blueking-service-governance/libs/bkms-adapter/polaris"
	"github.com/maypok86/otter/v2"
	"github.com/pkg/errors"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
)

// consumerIdleTTL 消费端超过该时长未使用即被关闭：接入点地址修改或删除后，旧的消费端不会再被引用
const consumerIdleTTL = 30 * time.Minute

// consumerFactory 创建消费端，签名同 polarisadapter.NewConsumer
type consumerFactory func(ctx context.Context, joinPoint string, addresses []string) (polarisadapter.Consumer, error)

type consumerCache = otter.Cache[string, polarisadapter.Consumer]

type consumerCacheOptions = otter.Options[string, polarisadapter.Consumer]

// consumerPool 按接入点缓存消费端：懒加载、并发安全，同一缓存键并发首次请求只创建一个消费端，
// 创建失败不缓存，下次请求重试；超过 consumerIdleTTL 未使用的消费端被移除并关闭
type consumerPool struct {
	newConsumer consumerFactory
	cache       *consumerCache
}

func newConsumerPool(newConsumer consumerFactory) *consumerPool {
	return newConsumerPoolWith(newConsumer, &consumerCacheOptions{})
}

// newConsumerPoolWith 在 opts 的基础上创建消费端池，opts 中的过期策略与删除回调会被覆盖
func newConsumerPoolWith(newConsumer consumerFactory, opts *consumerCacheOptions) *consumerPool {
	opts.ExpiryCalculator = otter.ExpiryAccessing[string, polarisadapter.Consumer](consumerIdleTTL)
	opts.OnDeletion = closeDeletedConsumer
	return &consumerPool{newConsumer: newConsumer, cache: otter.Must(opts)}
}

// get 返回接入点的消费端，未命中时创建并缓存
func (p *consumerPool) get(ctx context.Context, endpoint Endpoint) (polarisadapter.Consumer, error) {
	return p.cache.Get(ctx, endpoint.cacheKey(), otter.LoaderFunc[string, polarisadapter.Consumer](
		func(ctx context.Context, _ string) (polarisadapter.Consumer, error) {
			// 消费端由多个请求共用，不能因为首个请求被取消而创建失败
			consumer, err := p.newConsumer(context.WithoutCancel(ctx), endpoint.JoinPoint, endpoint.Addresses)
			if err != nil {
				return nil, errors.Wrapf(err, "create polaris consumer for %v", endpoint.Addresses)
			}
			return consumer, nil
		},
	))
}

// closeDeletedConsumer 消费端被移出缓存后释放 SDK 资源
func closeDeletedConsumer(e otter.DeletionEvent[string, polarisadapter.Consumer]) {
	if err := e.Value.Close(); err != nil {
		log.WarnNoContextf("close polaris consumer (%s): %v", e.Cause, err)
		return
	}
	log.InfoNoContextf("closed polaris consumer (%s)", e.Cause)
}
