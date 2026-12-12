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

package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"

	bkmscache "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/cache"
	rediscache "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/cache/redis"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
)

const (
	// DefaultCacheTTL 是请求凭据认证结果的默认缓存时长。
	DefaultCacheTTL = 3 * time.Minute

	// authCacheName 是认证缓存模块名，完整 Redis Key 形如 bkms-srv:auth:<schemaVersion>:<credType>:<sha256>。
	// 认证流程运行在租户解析之前，属于全局共享缓存键，不加 tenant 前缀（见 design_notes/tenant_isolation.md 8.2）。
	authCacheName = "auth"

	// authCacheSchemaVersion 是缓存值结构版本号，拼入 Key 以支持滚动升级期间的平滑演进：
	// 当 cachedAuthProfile 发生不兼容变更或新增调用方必需的字段时，递增此版本号即可让新旧 Pod 读写独立命名空间，
	// 避免新旧版本互相覆写缓存抖动，旧版本 Key 在 TTL 后自然过期淘汰。
	authCacheSchemaVersion = "v1"

	// minCacheTTL 是认证缓存的最小有效 TTL（同时避免 go-redis/cache/v9 对小于 1s 的 TTL 回落为 1h）。
	minCacheTTL = time.Second

	// authCacheDeleteTimeout 是认证缓存清理脏键时的 Redis 删除超时上限，避免慢 Redis 阻塞返回。
	authCacheDeleteTimeout = time.Second
)

// cachedAuthProfile 是写入 Redis 的认证结果快照，仅包含非敏感的 Profile 字段，绝不缓存原始凭据（UserCredential）。
//
// 不直接 JSON 序列化 userprofile.Profile 的原因：
//  1. userprofile.Profile.TenantID 带 `json:"-"` 标签，直接 JSON 序列化会丢失租户信息；
//  2. 独立投影配合 authCacheSchemaVersion 和下方 cachedProfileFieldsGuard，可显式管控缓存字段升级。
type cachedAuthProfile struct {
	ID        bson.ObjectID `json:"id,omitempty"`
	Username  string        `json:"username"`
	TenantID  string        `json:"tenantId"`
	TimeZone  string        `json:"timeZone,omitempty"`
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt"`
}

// cachedProfileFieldsGuard 在编译期校验 userprofile.Profile 字段集合是否变更：
// 若 userprofile.Profile 新增或修改字段，此处会触发编译错误，提醒同步更新 cachedAuthProfile 并评估是否递增 authCacheSchemaVersion。
var _ = func(p userprofile.Profile) {
	type cachedProfileFieldsGuard struct {
		ID        bson.ObjectID
		TenantID  string
		Username  string
		TimeZone  string
		CreatedAt time.Time
		UpdatedAt time.Time
	}
	_ = cachedProfileFieldsGuard(p)
}

func toCachedAuthProfile(p *userprofile.Profile) cachedAuthProfile {
	return cachedAuthProfile{
		ID:        p.ID,
		Username:  p.Username,
		TenantID:  p.TenantID,
		TimeZone:  p.TimeZone,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

func (c cachedAuthProfile) toProfile() *userprofile.Profile {
	return &userprofile.Profile{
		ID:        c.ID,
		Username:  c.Username,
		TenantID:  c.TenantID,
		TimeZone:  c.TimeZone,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
}

func (c cachedAuthProfile) isValid() bool {
	return c.Username != "" && c.TenantID != ""
}

// authCache 按凭据摘要缓存认证后的 userprofile.Profile，底层复用 rediscache.Cache.Once 提供并发合并与 Redis 故障自动降级。
type authCache struct {
	store *rediscache.Cache
	ttl   time.Duration
}

func newAuthCache(ttl time.Duration, storeOpts ...rediscache.Option) (*authCache, error) {
	if ttl <= 0 {
		return nil, nil
	}
	if ttl < minCacheTTL {
		return nil, errors.Errorf("auth cache TTL must be at least %s, got %s", minCacheTTL, ttl)
	}
	opts := append([]rediscache.Option{
		rediscache.WithJSONCodec(),
	}, storeOpts...)
	return &authCache{
		store: rediscache.NewCache(authCacheName, opts...),
		ttl:   ttl,
	}, nil
}

// getOrLoad 按凭据查询缓存中的 Profile；未命中时通过 Once 合并并发回源执行 load 并写回缓存。
func (c *authCache) getOrLoad(
	ctx context.Context,
	cred UserCredential,
	load func(ctx context.Context) (*userprofile.Profile, error),
) (*userprofile.Profile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	key, ok := cacheKeyForCredential(cred)
	if !ok {
		loadCtx, cancel := context.WithTimeout(ctx, authTimeout)
		defer cancel()
		return load(loadCtx)
	}

	// 将共享回源（singleflight）的生命周期与当前请求的等待生命周期分离：
	//  - 后台 goroutine 使用 WithoutCancel + authTimeout 调用 store.Once，确保首个发起方断开时不会连坐取消同组其余等待者的回源；
	//  - 当前请求通过 select 监听原始 ctx.Done()，客户端断开或请求超时时可立即退出；
	//  - buffered channel（容量 1）与值传递 cachedAuthProfile 确保提前退出时无 goroutine 泄漏与数据竞争。
	//
	// Tradeoff（刻意保留 go-redis/cache.Once，不自维护 singleflight 及分阶段超时包装）：
	//  1. Once 内部 Redis GET / 回源 load / Redis SET 共用同一个 loadCtx（authTimeout），单次 Redis 操作超时依赖底层
	//     *redis.Client 配置；若 Redis 出现丢包/连接卡住且触发重试，GET 阶段可能消耗较多 loadCtx 预算；
	//  2. 若仅有的单个调用方在 Once 已启动后取消，后台仍会在 authTimeout 内完成本次调用（不再追踪等待者计数做联动取消）。
	type onceResult struct {
		profile cachedAuthProfile
		err     error
	}
	done := make(chan onceResult, 1)
	go func() {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), authTimeout)
		defer cancel()

		var cached cachedAuthProfile
		err := c.store.Once(loadCtx, key, &cached, c.ttl, func(fnCtx context.Context) (any, error) {
			profile, loadErr := load(fnCtx)
			if loadErr != nil {
				return nil, loadErr
			}
			return toCachedAuthProfile(profile), nil
		})
		done <- onceResult{profile: cached, err: err}
	}()

	var cached cachedAuthProfile
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-done:
		if res.err != nil {
			return nil, res.err
		}
		cached = res.profile
	}

	// 防御性校验：若命中了缺关键字段的异常缓存，剔除脏键后直接报错返回，
	// 避免静默放行残缺 Profile 或在源数据本身无效时递归重入；下次请求将自然重新回源并写回有效缓存。
	if !cached.isValid() {
		delCtx, cancelDel := context.WithTimeout(ctx, authCacheDeleteTimeout)
		defer cancelDel()
		_ = c.store.Delete(delCtx, key)
		return nil, errors.Errorf("invalid cached auth profile for key %s: missing username or tenant", key.Key())
	}

	return cached.toProfile(), nil
}

// cacheKeyForCredential 生成带结构版本号与凭据 SHA-256 摘要的缓存键。
// 对原始凭据做哈希是为了防止明文 bk_token / bk_ticket / access_token 出现在 Redis 键名、慢日志及 redisotel 链路追踪中。
func cacheKeyForCredential(cred UserCredential) (bkmscache.Key, bool) {
	credKey := cred.CredKey()
	credVal := cred.CredValue()
	if credKey == "" || credVal == "" {
		return nil, false
	}
	sum := sha256.Sum256([]byte(credVal))
	return bkmscache.NewStringKey(
		fmt.Sprintf("%s:%s:%s", authCacheSchemaVersion, credKey, hex.EncodeToString(sum[:])),
	), true
}
