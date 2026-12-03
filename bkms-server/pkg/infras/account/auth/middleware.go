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

// Package auth authenticates BlueKing users in Gin requests.
package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const (
	// authTimeout 调用认证后端服务的超时时间。
	authTimeout = 10 * time.Second
	// missingTenantErrorMsg 是多租户模式下凭据已识别用户但无法确定所属租户时的统一提示文案。
	missingTenantErrorMsg = "user tenant cannot be determined from credential, please re-login"
)

// ErrUserTenantMissing 表示多租户模式下凭据已识别用户但无法确定所属租户（需用户重新登录以同步 Profile），
// 与基础设施层漏传租户上下文的 tenant.ErrTenantIDRequired 区分，避免把服务端 bug 误判为 400。
var ErrUserTenantMissing = errors.New("user tenant is missing")

// Config 是用户认证器配置。
type Config struct {
	// BackendType 是短期登录票据使用的后端类型，例如 bk_ticket 或 bk_token（默认 bk_token）。
	BackendType string
	// LoginURL 是登录页根地址，用于拼接 /plain/；未配网关时也作为直连校验的 host。
	LoginURL string
	// AuthBaseURL 是蓝鲸 API 网关令牌服务基础地址，供 APIGatewayTokenClient 使用。
	AuthBaseURL string
	// SSMBaseURL 是蓝鲸 SSM 服务基础地址；BackendType 为 bk_token 且非空时供 SSMTokenClient 使用。
	SSMBaseURL string
	// EnableBkLoginUserinfoAuth 为 true 时，bk_token 认证走 bk-login 网关 userinfo。
	EnableBkLoginUserinfoAuth bool
	// EnableMultiTenantMode 控制是否启用多租户模式：
	// 关闭时上层统一将用户租户规整为 default；开启时要求能确定非空的用户租户。
	EnableMultiTenantMode bool
	// BkApiUrlTmpl 是蓝鲸网关地址模板，走 API 网关时用于构造 bk-login 客户端。
	BkApiUrlTmpl string
	// BkLoginStage 是 bk-login 网关 stage；为空时由 sdk 默认使用 prod。
	BkLoginStage string
	// BkAppCode 应用 ID，走 API 网关或调用令牌服务时需要。
	BkAppCode string
	// BkAppSecret 应用密钥，走 API 网关或调用令牌服务时需要。
	BkAppSecret string
	// AllowSetUserInHeader 允许通过请求头直接设置已认证用户，仅可用于本地开发和测试。
	AllowSetUserInHeader bool
}

// Result 表示完整的用户认证结果，包括认证失败的请求。
type Result struct {
	// RequestUser 是认证结果中的用户信息；仅当已通过认证且持有有效 Profile 时为 User，否则为 AnonymousUser。
	RequestUser RequestUser

	// LoginURL 是提供给客户端的有效登录地址。
	LoginURL string
	// ErrorMsg 是认证过程中发生的错误信息，认证成功时为空。
	ErrorMsg string

	// internalErr 记录上层持久化或读取本地用户资料时的基础设施故障，返回 500。
	internalErr error
	// missingTenant 标记凭据本身已识别用户但无法确定所属租户（多租户模式下返回 400 提示重新登录，区别于 401）。
	missingTenant bool
}

type resultContextKey struct{}

// GetResult 获取中间件写入请求上下文的认证结果。
func GetResult(ctx context.Context) (Result, bool) {
	result, ok := ctx.Value(resultContextKey{}).(Result)
	return result, ok
}

// Authenticator 串联底层凭据解析器（UserResolver），并在上层统一完成租户规整、Profile 持久化与请求上下文注入。
//
// 分层处理链路：
//
//	HTTP Request
//	  │
//	  ├─ 1. HeaderUserResolver   (仅 AllowSetUserInHeader: 解析请求头)
//	  ├─ 2. LoginTicketResolver  (Cookie/Header 短期票据 ──> AuthBackend)
//	  │     └─ AuthenticateLogin 到此为止，供 /user_token/token 复用
//	  └─ 3. AccessTokenResolver  (Bearer 长期令牌 ──> TokenClient, UsernameOnly=true)
//	  │
//	  ▼ 产出 ResolvedUser（解析器层不涉及 DB / 模式 / Profile）
//	Authenticator.resolveProfile（上层规整租户并落库/读取 Profile）
//	  ├─ 短期票据 / 测试头: 规整 TenantID（单租户="default"，多租户要求非空）──> userprofile.Sync
//	  └─ 长期令牌 (UsernameOnly): 单租户读取或初始化 default Profile；多租户 userprofile.GetByUsername
//	  │
//	  ▼ 产出 User(Profile)
//	注入 ctx: User(Profile) + Profile.TenantID
//
// 外部客户端按 Config 选型：
//
//	AuthBackend (短期票据):
//	  ├─ bk_ticket ──> BkTicketAuthBackend (直连 LoginURL，仅单租户模式支持)
//	  └─ bk_token / ""
//	       ├─ EnableMultiTenantMode || EnableBkLoginUserinfoAuth ──> BkTokenApigwAuthBackend (网关 userinfo，含租户/时区)
//	       └─ 其他情况 ──> BkTokenAuthBackend (直连 LoginURL，仅用户名)
//
//	TokenClient (长期令牌，可通过 TokenClient() 复用于签发/刷新):
//	  ├─ (bk_token / "") && SSMBaseURL != "" ──> SSMTokenClient (直连蓝鲸 SSM)
//	  └─ 其他情况 ──> APIGatewayTokenClient (调用 AuthBaseURL)
type Authenticator struct {
	loginURL              string
	tokenClient           usertoken.TokenClient
	loginResolver         UserResolver
	requestResolver       UserResolver
	db                    *mongo.Database
	enableMultiTenantMode bool
}

// NewAuthenticator 根据配置构造完整的 Authenticator。
func NewAuthenticator(
	ctx context.Context,
	cfg Config,
	db *mongo.Database,
) (*Authenticator, error) {
	authBackend, backendType, err := getBackend(cfg)
	if err != nil {
		return nil, err
	}
	tokenClient := newTokenClient(ctx, cfg, backendType)

	return newAuthenticatorWithDeps(
		authBackend,
		backendType,
		tokenClient,
		db,
		cfg.AllowSetUserInHeader,
		cfg.EnableMultiTenantMode,
	), nil
}

func newAuthenticatorWithDeps(
	authBackend AuthBackend,
	backendType string,
	tokenClient usertoken.TokenClient,
	db *mongo.Database,
	allowSetUserInHeader bool,
	enableMultiTenantMode bool,
) *Authenticator {
	var loginChain []UserResolver
	if allowSetUserInHeader {
		loginChain = append(loginChain, NewHeaderUserResolver())
	}
	loginChain = append(loginChain, NewLoginTicketResolver(authBackend, backendType))

	requestChain := append(
		append([]UserResolver(nil), loginChain...),
		NewAccessTokenResolver(tokenClient),
	)

	return &Authenticator{
		loginURL:              authBackend.GetLoginUrl(),
		tokenClient:           tokenClient,
		loginResolver:         ChainUserResolvers(loginChain...),
		requestResolver:       ChainUserResolvers(requestChain...),
		db:                    db,
		enableMultiTenantMode: enableMultiTenantMode,
	}
}

// Optional 返回不中止未认证请求的中间件；一旦认证成功，会同时向请求上下文注入可用的 Profile 与请求租户。
func (a *Authenticator) Optional() gin.HandlerFunc {
	return a.middleware(false)
}

// Required 返回要求有效用户认证并注入可用 Profile 与请求租户上下文的中间件。
func (a *Authenticator) Required() gin.HandlerFunc {
	return a.middleware(true)
}

// AuthenticateLogin 仅通过短期登录票据（及开发模式下测试头）解析用户，并在上层完成租户规整与 Profile 持久化。
// 供 /user_token/token 等基于浏览器登录态签发长期访问令牌的接口直接复用。
func (a *Authenticator) AuthenticateLogin(ctx context.Context, request *http.Request) (User, bool, error) {
	resolved, matched, err := a.loginResolver.Resolve(ctx, request)
	if !matched || err != nil {
		return User{}, matched, err
	}
	profile, err := a.resolveProfile(ctx, resolved)
	if err != nil {
		return User{}, true, err
	}
	return NewUser(*profile, resolved.Cred), true, nil
}

// TokenClient 返回构造时初始化的访问令牌客户端，供令牌签发、刷新与校验接口共享同一实例。
func (a *Authenticator) TokenClient() usertoken.TokenClient {
	return a.tokenClient
}

func (a *Authenticator) middleware(abortWhenUnauthorized bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		result := a.authenticate(c.Request.Context(), c.Request)
		ctx := injectResult(c.Request.Context(), result)

		if result.RequestUser.IsAuthenticated() {
			//tenancy:allow set-tenant 认证中间件根据已认证用户 Profile.TenantID 注入请求租户
			ctx = tenant.WithTenantID(ctx, result.RequestUser.GetProfile().TenantID)
		} else if abortWhenUnauthorized {
			a.abortUnauthorized(c, ctx, result)
			return
		} else if result.internalErr != nil {
			log.Errorf(ctx, "optional authenticate failed: %v", result.internalErr)
		}

		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func (a *Authenticator) authenticate(ctx context.Context, request *http.Request) Result {
	result := Result{RequestUser: AnonymousUser{}, LoginURL: a.loginURL}

	ctx, cancel := context.WithTimeout(ctx, authTimeout)
	defer cancel()

	resolved, matched, err := a.requestResolver.Resolve(ctx, request)
	if !matched {
		result.ErrorMsg = "no token or access token can be found"
		return result
	}
	if err != nil {
		result.RequestUser = AnonymousUser{Cred: resolved.Cred}
		result.ErrorMsg = err.Error()
		return result
	}

	profile, err := a.resolveProfile(ctx, resolved)
	if err != nil {
		result.RequestUser = AnonymousUser{Cred: resolved.Cred}
		if errors.Is(err, ErrUserTenantMissing) {
			result.missingTenant = true
			result.ErrorMsg = missingTenantErrorMsg
		} else {
			result.internalErr = err
			result.ErrorMsg = err.Error()
		}
		return result
	}

	result.RequestUser = NewUser(*profile, resolved.Cred)
	return result
}

// resolveProfile 在认证上层统一完成租户规整与用户资料持久化/读取，保证返回的 Profile 始终完整可用。
func (a *Authenticator) resolveProfile(ctx context.Context, resolved ResolvedUser) (*userprofile.Profile, error) {
	if resolved.UsernameOnly {
		return a.resolveUsernameOnlyProfile(ctx, resolved.Username)
	}
	tenantID, err := a.normalizeTenantID(resolved.TenantID)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve tenant for user %s", resolved.Username)
	}
	profile, err := userprofile.Sync(ctx, a.db, tenantID, resolved.Username, resolved.TimeZone)
	if err != nil {
		return nil, errors.Wrapf(err, "sync user profile %s", resolved.Username)
	}
	return profile, nil
}

func (a *Authenticator) resolveUsernameOnlyProfile(
	ctx context.Context,
	username string,
) (*userprofile.Profile, error) {
	profile, err := userprofile.GetByUsername(ctx, a.db, username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, errors.Wrapf(err, "resolve username-only profile %s", username)
	}
	found := err == nil

	if a.enableMultiTenantMode {
		// 多租户模式下长期令牌仅含 username、无法推断所属租户，不能现场初始化，只能复用登录态已落库的 Profile
		if !found {
			return nil, errors.Wrapf(
				ErrUserTenantMissing,
				"user profile %s not found in multi-tenant mode",
				username,
			)
		}
		if profile.TenantID == "" {
			return nil, errors.Wrapf(
				ErrUserTenantMissing,
				"user profile %s has empty tenant id",
				username,
			)
		}
		return profile, nil
	}

	if found {
		return profile, nil
	}
	//tenancy:allow default-tenant 单租户模式下首次使用长期访问令牌时以 default 租户初始化用户 Profile
	created, err := userprofile.Upsert(ctx, a.db, tenant.DefaultTenantID, username, "")
	if err != nil {
		return nil, errors.Wrapf(err, "init user profile %s in default tenant", username)
	}
	return created, nil
}

func (a *Authenticator) normalizeTenantID(rawTenantID string) (string, error) {
	if !a.enableMultiTenantMode {
		//tenancy:allow default-tenant 单租户模式下已认证用户的所属租户固定规整为 default
		return tenant.DefaultTenantID, nil
	}
	if rawTenantID == "" {
		return "", ErrUserTenantMissing
	}
	return rawTenantID, nil
}

func (a *Authenticator) abortUnauthorized(c *gin.Context, ctx context.Context, result Result) {
	switch {
	case result.internalErr != nil:
		log.Errorf(ctx, "authenticate request failed: %v", result.internalErr)
		abortAuthError(
			c,
			http.StatusInternalServerError,
			"INTERNAL_SERVER_ERROR",
			"internal server error",
		)
	case result.missingTenant:
		// 刻意返回 400 而非 401：
		// 1) 主要场景是 CLI/API 持有效 access_token 但本地尚无 Profile，返回 401 会误导调用方刷新 token；
		// 2) 前端对 401 会带 is_signin=1 自动跳转登录页，若上游异常持续缺租户会导致无限重定向循环，400 则直接弹窗展示提示。
		abortAuthError(
			c,
			http.StatusBadRequest,
			"INVALID_REQUEST",
			missingTenantErrorMsg,
		)
	default:
		abortAuthError(
			c,
			http.StatusUnauthorized,
			"UNAUTHENTICATED",
			"unauthorized",
		)
	}
}

// abortAuthError 输出与 bkerrs.GinErrorOutput 一致的错误信封（不直接 import bkerrs 以避免 auth -> bkerrs -> perm -> auth 循环依赖）。
func abortAuthError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
			"system":  "bkms",
			"module":  "bkms-server",
			"details": []map[string]any{},
		},
	})
}

func injectResult(ctx context.Context, result Result) context.Context {
	ctx = context.WithValue(ctx, resultContextKey{}, result)
	if user, ok := result.RequestUser.(User); ok {
		ctx = WithUser(ctx, user)
	}
	return ctx
}
