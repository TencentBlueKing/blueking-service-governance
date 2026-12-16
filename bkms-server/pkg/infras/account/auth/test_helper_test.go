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
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"

	rediscache "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/cache/redis"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// authFixture 集中管理认证相关单测共用的测试依赖与清理逻辑。
type authFixture struct {
	authBackend *MockAuthBackend
	tokenClient *usertoken.MockTokenClient
	backendType string
	db          *mongo.Database
	username    string
}

type testAuthConfig struct {
	cacheTTL             time.Duration
	cacheStoreOpts       []rediscache.Option
	allowSetUserInHeader bool
	multiTenant          bool
}

func newAuthFixture(userPrefix, backendType string) *authFixture {
	authBackend := NewMockAuthBackend(GinkgoT())
	authBackend.EXPECT().GetLoginUrl().Return("http://login.example.com/plain/").Maybe()

	db := testutil.NewDB(GinkgoT())
	profiles := testutil.NewStore(GinkgoT(), userprofile.Meta)
	username := userPrefix + "-" + stringx.Random(6)
	DeferCleanup(func() {
		_ = profiles.DeleteIfExists(context.Background(), userprofile.ByUsername(username), store.TenantAll())
	})

	return &authFixture{
		authBackend: authBackend,
		tokenClient: usertoken.NewMockTokenClient(GinkgoT()),
		backendType: backendType,
		db:          db,
		username:    username,
	}
}

func (f *authFixture) authenticator(cfg testAuthConfig) *Authenticator {
	cache, err := newAuthCache(cfg.cacheTTL, cfg.cacheStoreOpts...)
	Expect(err).NotTo(HaveOccurred())
	return newAuthenticatorWithDeps(
		f.authBackend,
		f.backendType,
		f.tokenClient,
		f.db,
		cache,
		cfg.allowSetUserInHeader,
		cfg.multiTenant,
	)
}

func newBearerRequest(token string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func serveWithMiddleware(req *http.Request, middlewares ...gin.HandlerFunc) *httptest.ResponseRecorder {
	return serveWithHandler(req, combineHandlers(middlewares, func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})...)
}

func serveWithHandler(req *http.Request, handlers ...gin.HandlerFunc) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	router := gin.New()
	router.GET("/", handlers...)
	router.ServeHTTP(recorder, req)
	return recorder
}

func combineHandlers(middlewares []gin.HandlerFunc, handler gin.HandlerFunc) []gin.HandlerFunc {
	out := make([]gin.HandlerFunc, 0, len(middlewares)+1)
	out = append(out, middlewares...)
	out = append(out, handler)
	return out
}
