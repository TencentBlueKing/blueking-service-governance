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
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	rediscache "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/cache/redis"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth/backends"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	bkmsredis "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/redis"
)

var _ = Describe("Authentication Redis cache", func() {
	var f *authFixture

	BeforeEach(func() {
		Expect(bkmsredis.Client().FlushDB(context.Background()).Err()).To(Succeed())
		f = newAuthFixture("cache-user", config.AuthBackendBkToken)
	})

	It("caches login ticket profile for 3 minutes with hashed versioned key", func() {
		const rawToken = "secret-bk-token-123"
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return(rawToken)
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawToken).
			Return(&backends.UserInfo{ID: f.username, TenantID: "tenant-a", TimeZone: "Asia/Tokyo"}, nil).
			Once()

		authenticator := f.authenticator(testAuthConfig{cacheTTL: DefaultCacheTTL, multiTenant: true})

		By("First request hits upstream and stores Profile under hashed versioned key")
		first := authenticator.authenticate(context.Background(), httptest.NewRequest(http.MethodGet, "/", nil))
		firstUser, ok := first.RequestUser.(User)
		Expect(ok).To(BeTrue())
		Expect(firstUser.Profile.ID).NotTo(BeZero())
		Expect(firstUser.Profile.Username).To(Equal(f.username))
		Expect(firstUser.Profile.TenantID).To(Equal("tenant-a"))
		Expect(firstUser.Profile.TimeZone).To(Equal("Asia/Tokyo"))
		Expect(firstUser.Cred.BkToken).To(Equal(rawToken))

		keys := allCacheKeys()
		Expect(keys).To(HaveLen(1))
		Expect(keys[0]).To(HavePrefix(cacheKeyPrefix("bk_token")))
		Expect(keys[0]).NotTo(ContainSubstring(rawToken))

		cli := bkmsredis.Client()
		ttl, err := cli.TTL(context.Background(), keys[0]).Result()
		Expect(err).NotTo(HaveOccurred())
		Expect(ttl).To(BeNumerically("~", DefaultCacheTTL, 5*time.Second))

		rawVal, err := cli.Get(context.Background(), keys[0]).Result()
		Expect(err).NotTo(HaveOccurred())
		Expect(rawVal).NotTo(ContainSubstring(rawToken))

		By("Second request hits cache without calling upstream")
		second := authenticator.authenticate(context.Background(), httptest.NewRequest(http.MethodGet, "/", nil))
		secondUser, ok := second.RequestUser.(User)
		Expect(ok).To(BeTrue())
		Expect(secondUser.Profile.ID).To(Equal(firstUser.Profile.ID))
		Expect(secondUser.Profile.TenantID).To(Equal("tenant-a"))
		Expect(secondUser.Profile.TimeZone).To(Equal("Asia/Tokyo"))
		Expect(secondUser.Cred.BkToken).To(Equal(rawToken))
	})

	It("caches Bearer access token profile under access_token namespace", func() {
		_, err := userprofile.Upsert(context.Background(), f.db, "tenant-a", f.username, "Asia/Shanghai")
		Expect(err).NotTo(HaveOccurred())

		const rawAccessToken = "bearer-secret-token"
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return("")
		f.tokenClient.EXPECT().GetUserInfo(mock.Anything, rawAccessToken).Return(f.username, nil).Once()

		authenticator := f.authenticator(testAuthConfig{cacheTTL: DefaultCacheTTL, multiTenant: true})

		for range 2 {
			res := authenticator.authenticate(context.Background(), newBearerRequest(rawAccessToken))
			user, ok := res.RequestUser.(User)
			Expect(ok).To(BeTrue())
			Expect(user.Profile.Username).To(Equal(f.username))
			Expect(user.Profile.TenantID).To(Equal("tenant-a"))
			Expect(user.Cred.AccessToken).To(Equal(rawAccessToken))
		}

		keys := allCacheKeys()
		Expect(keys).To(HaveLen(1))
		Expect(keys[0]).To(HavePrefix(cacheKeyPrefix("access_token")))
	})

	It("coalesces concurrent misses via Once and lets canceled callers exit promptly", func() {
		const rawToken = "concurrent-bk-token"
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return(rawToken)

		var calls atomic.Int32
		// started 用于通知主线程首个请求已进入回源；release 用于人为阻塞回源，确保其余并发请求进入 singleflight 排队
		started := make(chan struct{})
		release := make(chan struct{})
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawToken).RunAndReturn(
			func(ctx context.Context, _ string) (*backends.UserInfo, error) {
				// 仅首次进入时关闭 started 并等待放行；若并发合并失效，避免重复 close panic 并交由下方 calls 断言报错
				if calls.Add(1) == 1 {
					close(started)
					<-release
				}
				Expect(ctx.Err()).NotTo(HaveOccurred())
				return &backends.UserInfo{ID: f.username, TenantID: "tenant-a", TimeZone: "UTC"}, nil
			},
		).Once()

		authenticator := f.authenticator(testAuthConfig{cacheTTL: DefaultCacheTTL, multiTenant: true})

		firstCtx, cancelFirst := context.WithCancel(context.Background())
		defer cancelFirst()
		waiterCtx, cancelWaiter := context.WithCancel(context.Background())
		defer cancelWaiter()

		var firstRes, waiterRes Result
		firstDone := make(chan struct{})
		waiterDone := make(chan struct{})

		// 先单独启动携带 firstCtx 的首个请求并确认其已进入回源，确保被取消的一定是实际的 singleflight 发起者
		go func() {
			defer close(firstDone)
			firstRes = authenticator.authenticate(firstCtx, httptest.NewRequest(http.MethodGet, "/", nil))
		}()
		<-started

		// 再启动其余并发请求：其中 1 个也会被取消，其余 4 个应持续等待并拿到共享回源结果
		go func() {
			defer close(waiterDone)
			waiterRes = authenticator.authenticate(waiterCtx, httptest.NewRequest(http.MethodGet, "/", nil))
		}()

		const survivingWorkers = 4
		results := make([]Result, survivingWorkers)
		var wg sync.WaitGroup
		wg.Add(survivingWorkers)
		for i := range survivingWorkers {
			go func(idx int) {
				defer wg.Done()
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				results[idx] = authenticator.authenticate(context.Background(), req)
			}(i)
		}

		// 等待其余并发请求进入 singleflight 队列
		time.Sleep(20 * time.Millisecond)

		// 在回源仍阻塞时取消发起者与一个等待者，两者均应立即退出，且不连坐影响其余等待者
		cancelFirst()
		cancelWaiter()
		Eventually(firstDone, time.Second).Should(BeClosed())
		Eventually(waiterDone, time.Second).Should(BeClosed())
		Expect(firstRes.RequestUser.IsAuthenticated()).To(BeFalse())
		Expect(errors.Is(firstRes.internalErr, context.Canceled)).To(BeTrue())
		Expect(waiterRes.RequestUser.IsAuthenticated()).To(BeFalse())
		Expect(errors.Is(waiterRes.internalErr, context.Canceled)).To(BeTrue())

		close(release)
		wg.Wait()

		Expect(calls.Load()).To(Equal(int32(1)))
		for i := range survivingWorkers {
			Expect(results[i].RequestUser.IsAuthenticated()).To(BeTrue())
			Expect(results[i].RequestUser.GetProfile().TenantID).To(Equal("tenant-a"))
		}
		Expect(allCacheKeys()).To(HaveLen(1))
	})

	It("degrades to upstream authentication when Redis read fails", func() {
		const rawTicket = "redis-read-fail-ticket"
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return(rawTicket)
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawTicket).
			Return(&backends.UserInfo{ID: f.username, TenantID: "tenant-a", TimeZone: "UTC"}, nil).
			Once()

		readFailCli := testutil.NewHookedRedisClient(GinkgoT(), &testutil.RedisFaultHook{
			Cmd: "get",
			Err: errors.New("redis read error"),
		})

		authenticator := f.authenticator(testAuthConfig{
			cacheTTL:       DefaultCacheTTL,
			cacheStoreOpts: []rediscache.Option{rediscache.WithClient(readFailCli)},
			multiTenant:    true,
		})

		res := authenticator.authenticate(context.Background(), httptest.NewRequest(http.MethodGet, "/", nil))
		Expect(res.RequestUser.IsAuthenticated()).To(BeTrue())
		Expect(res.RequestUser.GetProfile().Username).To(Equal(f.username))
		Expect(res.RequestUser.GetProfile().TenantID).To(Equal("tenant-a"))
		Expect(allCacheKeys()).To(HaveLen(1))
	})

	It("still succeeds authentication when upstream succeeds but Redis write fails", func() {
		const rawTicket = "redis-write-fail-ticket"
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return(rawTicket)
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawTicket).
			Return(&backends.UserInfo{ID: f.username, TenantID: "tenant-a", TimeZone: "UTC"}, nil).
			Once()

		writeFailCli := testutil.NewHookedRedisClient(GinkgoT(), &testutil.RedisFaultHook{
			Cmd: "set",
			Err: errors.New("redis write error"),
		})

		authenticator := f.authenticator(testAuthConfig{
			cacheTTL:       DefaultCacheTTL,
			cacheStoreOpts: []rediscache.Option{rediscache.WithClient(writeFailCli)},
			multiTenant:    true,
		})

		res := authenticator.authenticate(context.Background(), httptest.NewRequest(http.MethodGet, "/", nil))
		Expect(res.RequestUser.IsAuthenticated()).To(BeTrue())
		Expect(res.RequestUser.GetProfile().Username).To(Equal(f.username))
		Expect(res.RequestUser.GetProfile().TenantID).To(Equal("tenant-a"))
		Expect(allCacheKeys()).To(BeEmpty())
	})

	It("returns promptly when caller context expires while Redis is slow", func() {
		const rawTicket = "redis-slow-ticket"
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return(rawTicket)
		// 后台 Once 解除阻塞后仍会触发一次回源；返回错误以跳过写缓存，并等待其退出避免影响后续用例清理
		bgDone := make(chan struct{})
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawTicket).RunAndReturn(
			func(_ context.Context, _ string) (*backends.UserInfo, error) {
				defer close(bgDone)
				return nil, errors.New("upstream aborted")
			},
		).Once()

		releaseRedis := make(chan struct{})
		slowCli := testutil.NewHookedRedisClient(GinkgoT(), &testutil.RedisFaultHook{
			Cmd:     "get",
			BlockCh: releaseRedis,
		})

		authenticator := f.authenticator(testAuthConfig{
			cacheTTL:       DefaultCacheTTL,
			cacheStoreOpts: []rediscache.Option{rediscache.WithClient(slowCli)},
			multiTenant:    true,
		})

		reqCtx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()

		start := time.Now()
		res := authenticator.authenticate(reqCtx, httptest.NewRequest(http.MethodGet, "/", nil))
		elapsed := time.Since(start)

		Expect(res.RequestUser.IsAuthenticated()).To(BeFalse())
		Expect(errors.Is(res.internalErr, context.DeadlineExceeded)).To(BeTrue())
		Expect(elapsed).To(BeNumerically("<", time.Second))

		close(releaseRedis)
		Eventually(bgDone, time.Second).Should(BeClosed())
	})

	It("does not cache verification errors or ErrUserTenantMissing", func() {
		const rawToken = "ephemeral-token"
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return(rawToken)
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawToken).
			Return(nil, errors.New("upstream invalid")).Once()
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawToken).
			Return(&backends.UserInfo{ID: f.username, TenantID: ""}, nil).Once()
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawToken).
			Return(&backends.UserInfo{ID: f.username, TenantID: "tenant-a"}, nil).Once()

		authenticator := f.authenticator(testAuthConfig{cacheTTL: DefaultCacheTTL, multiTenant: true})

		By("1. Verification error returns 401 and is not cached")
		rec1 := serveWithMiddleware(httptest.NewRequest(http.MethodGet, "/", nil), authenticator.Required())
		Expect(rec1.Code).To(Equal(http.StatusUnauthorized))
		Expect(allCacheKeys()).To(BeEmpty())

		By("2. Missing tenant returns 400 and is not cached")
		rec2 := serveWithMiddleware(httptest.NewRequest(http.MethodGet, "/", nil), authenticator.Required())
		Expect(rec2.Code).To(Equal(http.StatusBadRequest))
		Expect(allCacheKeys()).To(BeEmpty())

		By("3. Subsequent valid response succeeds and populates cache")
		rec3 := serveWithMiddleware(httptest.NewRequest(http.MethodGet, "/", nil), authenticator.Required())
		Expect(rec3.Code).To(Equal(http.StatusNoContent))
		Expect(allCacheKeys()).To(HaveLen(1))
	})

	It("bypasses cache for non-cacheable HeaderUserResolver and AuthenticateLogin", func() {
		const rawToken = "login-only-token"
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return(rawToken)
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawToken).
			Return(&backends.UserInfo{ID: f.username, TenantID: "tenant-a", TimeZone: "UTC"}, nil).
			Twice()

		authenticator := f.authenticator(testAuthConfig{
			cacheTTL:             DefaultCacheTTL,
			allowSetUserInHeader: true,
			multiTenant:          true,
		})

		By("HeaderUserResolver stays in the chain with Cacheable=false and skips cache")
		headerReq := httptest.NewRequest(http.MethodGet, "/", nil)
		headerReq.Header.Set(BKAuthKey, `{"userId":"`+f.username+`","tenantId":"tenant-a"}`)
		headerRes := authenticator.authenticate(context.Background(), headerReq)
		Expect(headerRes.RequestUser.IsAuthenticated()).To(BeTrue())
		Expect(allCacheKeys()).To(BeEmpty())

		By("AuthenticateLogin always verifies live against upstream without reading cache")
		for range 2 {
			loginReq := httptest.NewRequest(http.MethodGet, "/user_token/token", nil)
			user, matched, err := authenticator.AuthenticateLogin(context.Background(), loginReq)
			Expect(err).NotTo(HaveOccurred())
			Expect(matched).To(BeTrue())
			Expect(user.Profile.TenantID).To(Equal("tenant-a"))
		}
		Expect(allCacheKeys()).To(BeEmpty())
	})

	It("evicts invalid cached JSON and returns an error so the next request reloads cleanly", func() {
		const rawToken = "incomplete-schema-token"
		fullKey := fullCacheKey(UserCredential{BkToken: rawToken})
		// 模拟字段升级/异常数据导致缺少必填 tenantId
		Expect(bkmsredis.Client().Set(
			context.Background(), fullKey, `{"username":"`+f.username+`"}`, DefaultCacheTTL,
		).Err()).To(Succeed())

		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return(rawToken)
		f.authBackend.EXPECT().GetUserInfo(mock.Anything, rawToken).
			Return(&backends.UserInfo{ID: f.username, TenantID: "tenant-a", TimeZone: "UTC"}, nil).
			Once()

		authenticator := f.authenticator(testAuthConfig{cacheTTL: DefaultCacheTTL, multiTenant: true})

		By("1. First request detects invalid cached profile, evicts dirty key, and returns an error")
		first := authenticator.authenticate(context.Background(), httptest.NewRequest(http.MethodGet, "/", nil))
		Expect(first.RequestUser.IsAuthenticated()).To(BeFalse())
		Expect(first.internalErr).To(MatchError(ContainSubstring("invalid cached auth profile")))
		Expect(bkmsredis.Client().Exists(context.Background(), fullKey).Val()).To(Equal(int64(0)))

		By("2. Subsequent request reloads from upstream and repopulates valid cache")
		second := authenticator.authenticate(context.Background(), httptest.NewRequest(http.MethodGet, "/", nil))
		Expect(second.RequestUser.IsAuthenticated()).To(BeTrue())
		Expect(second.RequestUser.GetProfile().TenantID).To(Equal("tenant-a"))
		Expect(bkmsredis.Client().Exists(context.Background(), fullKey).Val()).To(Equal(int64(1)))
	})

	It("returns ok=false from cacheKeyForCredential when credential is empty", func() {
		_, ok := cacheKeyForCredential(UserCredential{})
		Expect(ok).To(BeFalse())
	})

	It("rejects sub-second cache TTL in NewAuthenticator", func() {
		_, err := NewAuthenticator(
			context.Background(),
			Config{
				BackendType: config.AuthBackendBkToken,
				LoginURL:    "http://login.example.com",
				CacheTTL:    500 * time.Millisecond,
			},
			f.db,
		)
		Expect(err).To(MatchError(ContainSubstring("auth cache TTL must be at least")))
	})
})

func allCacheKeys() []string {
	keys, err := bkmsredis.Client().Keys(context.Background(), "*").Result()
	Expect(err).NotTo(HaveOccurred())
	return keys
}

func cacheKeyPrefix(credType string) string {
	return rediscache.CacheKeyPrefix + ":" + authCacheName + ":" + authCacheSchemaVersion + ":" + credType + ":"
}

func fullCacheKey(cred UserCredential) string {
	key, ok := cacheKeyForCredential(cred)
	Expect(ok).To(BeTrue())
	return rediscache.CacheKeyPrefix + ":" + authCacheName + ":" + key.Key()
}
