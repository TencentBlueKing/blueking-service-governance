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

// Package redis provide redis cache implementation
package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-redis/cache/v9"
	"github.com/redis/go-redis/v9"

	bkmscache "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/cache"
	bkmsredis "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/redis"
)

// CacheKeyPrefix 模块名对应的 Cache Key 前缀
const CacheKeyPrefix = "bkms-srv"

type cacheConfig struct {
	cli       *redis.Client
	codecOpts cache.Options
}

// Option 配置 Cache 实例的可选项
type Option func(*cacheConfig)

// WithJSONCodec 使用标准库 JSON 作为缓存值的序列化方式（默认使用 go-redis/cache 的 msgpack+s2）
func WithJSONCodec() Option {
	return func(cfg *cacheConfig) {
		cfg.codecOpts.Marshal = json.Marshal
		cfg.codecOpts.Unmarshal = json.Unmarshal
	}
}

// WithClient 指定自定义 Redis 客户端（默认使用全局 bkmsredis.Client()，便于测试或隔离连接）。
func WithClient(cli *redis.Client) Option {
	return func(cfg *cacheConfig) {
		cfg.cli = cli
	}
}

// Cache 缓存实例
type Cache struct {
	name      string        // 缓存名称，用于区分不同的缓存资源
	keyPrefix string        // 缓存键前缀，用于区分不同业务模块
	cli       *redis.Client // redis client
	codec     *cache.Cache  // go-redis cache
}

// NewCache 新建 cache 实例
func NewCache(name string, opts ...Option) *Cache {
	cfg := &cacheConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	if cfg.cli == nil {
		cfg.cli = bkmsredis.Client()
	}
	cfg.codecOpts.Redis = cfg.cli

	// key: {cache_key_prefix}:{cache_name}:{raw_key}
	keyPrefix := fmt.Sprintf("%s:%s", CacheKeyPrefix, name)
	codec := cache.New(&cfg.codecOpts)

	return &Cache{
		name:      name,
		keyPrefix: keyPrefix,
		cli:       cfg.cli,
		codec:     codec,
	}
}

// Get 从 redis 中获取值，并存储到 value 中，如果获取不到，返回 error
func (c *Cache) Get(ctx context.Context, key bkmscache.Key, value any) error {
	k := c.genKey(key.Key())
	return c.codec.Get(ctx, k, value)
}

// Set 将 value 存储到 redis 中（键为 key 值），若 duration 为 0，则使用默认值（Cache.exp）
func (c *Cache) Set(ctx context.Context, key bkmscache.Key, value any, duration time.Duration) error {
	k := c.genKey(key.Key())
	return c.codec.Set(&cache.Item{
		Ctx:   ctx,
		Key:   k,
		Value: value,
		TTL:   duration,
	})
}

// Exists 检查 key 在 redis 中是否存在
func (c *Cache) Exists(ctx context.Context, key bkmscache.Key) bool {
	k := c.genKey(key.Key())
	return c.codec.Exists(ctx, k)
}

// Once 优先从缓存获取值；未命中时通过进程内 singleflight 合并同 key 的并发回源，
// 执行 fn 并将结果写入缓存后反序列化到 dest（dest 须为非 nil 指针）。
// fn 返回错误时不写缓存并原样返回该错误；Redis 读/写异常时自动降级直接执行 fn。
//
// 注意与权衡（复用 go-redis/cache.Once）：
//   - go-redis/cache 对 0 < duration < 1s 会回落到默认 1h，调用方应确保 duration >= 1s；
//   - Redis GET、回源 fn 与 Redis SET 共享传入的 ctx 总预算（单次 Redis 读写超时由底层 *redis.Client 配置及 ctx 共同决定）；
//   - 底层使用同步 singleflight.Do，等待期间不会主动响应单个调用方的 ctx 取消。
func (c *Cache) Once(
	ctx context.Context,
	key bkmscache.Key,
	dest any,
	duration time.Duration,
	fn func(context.Context) (any, error),
) error {
	k := c.genKey(key.Key())
	return c.codec.Once(&cache.Item{
		Ctx:   ctx,
		Key:   k,
		Value: dest,
		TTL:   duration,
		Do: func(item *cache.Item) (any, error) {
			return fn(item.Context())
		},
	})
}

// Delete 从 redis 中删除指定的键
func (c *Cache) Delete(ctx context.Context, key bkmscache.Key) error {
	k := c.genKey(key.Key())
	return c.codec.Delete(ctx, k)
}

func (c *Cache) genKey(key string) string {
	return c.keyPrefix + ":" + key
}
