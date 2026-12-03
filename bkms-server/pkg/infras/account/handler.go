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

package account

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
)

const (
	tokenRequestTimeout = 10 * time.Second
	// defaultTimeZone 是认证上游未返回用户时区时的兜底值
	defaultTimeZone = "Asia/Shanghai"
	// langCookieMaxAge 是语言偏好的 cookie 保留时长（1 年）
	langCookieMaxAge = 365 * 24 * 60 * 60
)

// LoginAuthenticator 基于短期浏览器登录态认证当前用户并持久化其 Profile（由 *auth.Authenticator 实现）。
type LoginAuthenticator interface {
	AuthenticateLogin(ctx context.Context, request *http.Request) (auth.User, bool, error)
}

// Config contains account API runtime configuration.
type Config struct {
	// AuthEnvName 是用户 token 签发时使用的环境
	AuthEnvName string
	// LoginURL 是 bk-login 服务的地址（可带路径），用于拼接重定向时的登录链接，协议沿用配置
	LoginURL string
	// PublicBaseURL 是 bkms 对外访问的基址（scheme + host），用于拼接登录后的回跳地址
	PublicBaseURL string
	// PublicPathPrefix 是对外访问的路径前缀（如 /api），请求路径未带该前缀时拼在 PublicBaseURL 之后
	PublicPathPrefix string
	// BkUserURL 是用户管理页面根地址，用于拼接个人中心地址
	BkUserURL string
	// CookieDomain 是语言偏好 cookie 写入的域，为空时只写在当前访问域名下
	CookieDomain string
	// EnableMultiTenantMode 开启多租户模式后，签发 access_token 时会通过 loginAuth 认证用户并落库 Profile
	EnableMultiTenantMode bool
}

// APIHandler implements the account Gin APIs.
type APIHandler struct {
	cfg         Config
	tokenClient usertoken.TokenClient
	loginAuth   LoginAuthenticator
}

// NewHandler creates an account API handler.
func NewHandler(
	cfg Config,
	tokenClient usertoken.TokenClient,
	loginAuth LoginAuthenticator,
) *APIHandler {
	return &APIHandler{
		cfg:         cfg,
		tokenClient: tokenClient,
		loginAuth:   loginAuth,
	}
}

// CreateToken gets an access token for the currently logged-in user.
//
//	@ID			CreateToken
//	@Summary	Get current user access token
//	@Tags		account
//	@Produce	json
//	@Router		/user_token/token [get]
func (h *APIHandler) CreateToken(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), tokenRequestTimeout)
	defer cancel()

	credentialName := h.tokenClient.CredentialName()
	var (
		username   string
		credential string
	)
	// 多租户模式下长期 access_token 校验仅能返回 username、不携带租户信息，必须先借短期登录态完成认证并落库用户所属租户，
	// 再复用同一份已校验身份签发令牌；单租户模式下租户固定为 default，保持直连令牌服务的轻量路径。
	if h.cfg.EnableMultiTenantMode {
		var ok bool
		username, credential, ok = h.resolveMultiTenantTokenSubject(ctx, c, credentialName)
		if !ok {
			return
		}
	} else {
		username, _ = c.Cookie("bk_uid")
		credential = usertoken.ExtractLoginCredential(c.Request, credentialName)
		if credential == "" || (h.tokenClient.RequiresUsername() && username == "") {
			h.handleMissingLoginCredential(c)
			return
		}
	}

	token, err := h.tokenClient.GetToken(
		ctx,
		username,
		map[string]string{credentialName: credential},
		h.cfg.AuthEnvName,
		parseNeedNewToken(c.Query("need_new_token")),
	)
	if err != nil {
		writeLegacyError(c, "get token error: "+err.Error())
		return
	}
	c.JSON(http.StatusOK, token)
}

func (h *APIHandler) resolveMultiTenantTokenSubject(
	ctx context.Context,
	c *gin.Context,
	credentialName string,
) (string, string, bool) {
	if h.loginAuth == nil {
		writeLegacyError(c, "multi-tenant token exchange is not properly configured.")
		return "", "", false
	}
	authedUser, matched, err := h.loginAuth.AuthenticateLogin(ctx, c.Request)
	if err != nil {
		if errors.Is(err, auth.ErrUserTenantMissing) {
			writeLegacyError(c, "get user tenant error: "+err.Error())
			return "", "", false
		}
		writeLegacyError(c, "authenticate user error: "+err.Error())
		return "", "", false
	}
	if !matched {
		h.handleMissingLoginCredential(c)
		return "", "", false
	}

	// 多租户下统一使用经服务端校验并已持久化 Profile 的用户名与同一份凭据签发令牌，
	// 防止请求混带多份凭据或伪造 bk_uid 导致落库用户与签发令牌用户分裂
	username := authedUser.GetID()
	credential := credentialFromAuthedUser(authedUser.Credential(), credentialName)
	if credential == "" || (h.tokenClient.RequiresUsername() && username == "") {
		writeLegacyError(c, "authenticated user credential does not match token service requirement.")
		return "", "", false
	}
	return username, credential, true
}

func (h *APIHandler) handleMissingLoginCredential(c *gin.Context) {
	if c.Query("redirect_login") != "true" {
		writeLegacyError(c, "no user credentials found in cookie, please login first.")
		return
	}
	if h.cfg.LoginURL == "" {
		writeLegacyError(c, `plugin config "bk_login_url" is required when redirect_login is true.`)
		return
	}
	if h.cfg.PublicBaseURL == "" {
		writeLegacyError(c, `config "httpServer.publicBaseURL" is required when redirect_login is true.`)
		return
	}
	loginURL, err := h.loginRedirectURL(c.Request)
	if err != nil {
		writeLegacyError(c, "build login redirect url error: "+err.Error())
		return
	}
	c.Redirect(http.StatusFound, loginURL)
}

func credentialFromAuthedUser(cred auth.UserCredential, credentialName string) string {
	switch credentialName {
	case usertoken.CredentialBkToken:
		return cred.BkToken
	case usertoken.CredentialBkTicket:
		return cred.BkTicket
	default:
		return ""
	}
}

// RefreshToken refreshes an access token.
//
//	@ID			RefreshToken
//	@Summary	Refresh user access token
//	@Tags		account
//	@Produce	json
//	@Router		/user_token/refresh [get]
func (h *APIHandler) RefreshToken(c *gin.Context) {
	refreshToken := c.Query("refresh_token")
	if refreshToken == "" {
		writeLegacyError(c, "refresh_token is required.")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), tokenRequestTimeout)
	defer cancel()
	token, err := h.tokenClient.RefreshToken(
		ctx, refreshToken, h.cfg.AuthEnvName, parseNeedNewToken(c.Query("need_new_token")),
	)
	if err != nil {
		writeLegacyError(c, "refresh token error: "+err.Error())
		return
	}
	c.JSON(http.StatusOK, token)
}

// ValidateToken validates an access token.
//
// The token is read from the "Authorization: Bearer" header first. The "access_token" query
// parameter is still accepted for released bkms-cli versions, but tokens in URLs leak into
// gateway and proxy logs, so new clients must use the header.
//
//	@ID				ValidateToken
//	@Summary		Validate user access token
//	@Description	优先从 Authorization: Bearer 请求头读取 token；access_token 查询参数仅为兼容旧版 CLI 保留
//	@Tags			account
//	@Produce		json
//	@Router			/user_token/validate [get]
func (h *APIHandler) ValidateToken(c *gin.Context) {
	accessToken := lo.CoalesceOrEmpty(auth.BearerToken(c.Request), c.Query("access_token"))
	if accessToken == "" {
		writeLegacyError(c, "access_token is required.")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), tokenRequestTimeout)
	defer cancel()
	username, err := h.tokenClient.GetUserInfo(ctx, accessToken)
	if err != nil {
		writeLegacyError(c, "validate token error: "+err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"username": username})
}

// GetCurrentUser returns the user authenticated by the auth middleware.
//
//	@ID				GetCurrentUser
//	@Summary		Get current user
//	@Description	未登录时返回 401，响应体为 {"loginURL": "...", "code": "1000"}
//	@Tags			account
//	@Produce		json
//	@Success		200	{object}	CurrentUserOutput
//	@Failure		400	{object}	LegacyErrorOutput
//	@Router			/simple_account/info [get]
func (h *APIHandler) GetCurrentUser(c *gin.Context) {
	// 直接从上下文中获取认证结果与已认证用户的可用 Profile
	result, ok := auth.GetResult(c.Request.Context())
	if !ok {
		writeLegacyError(c, "failed to get the authenticated user info, check the middleware config")
		return
	}
	if !result.RequestUser.IsAuthenticated() {
		c.JSON(http.StatusUnauthorized, gin.H{"loginURL": result.LoginURL, "code": "1000"})
		return
	}
	profile := auth.MustGetProfile(c.Request.Context())
	c.JSON(http.StatusOK, CurrentUserOutput{
		UserID:   profile.Username,
		TenantID: profile.TenantID,
		TimeZone: lo.CoalesceOrEmpty(profile.TimeZone, defaultTimeZone),
		// 未配置用户管理地址时为空，前端据此隐藏个人中心入口
		PersonalCenterURL: h.personalCenterURL(),
	})
}

// SetLanguage sets the current site language preference in cookie.
//
//	@ID			SetLanguage
//	@Summary	Set current site language
//	@Description	通过 blueking_language cookie 持久化站点语言偏好；当前支持 zh-cn、en，也接受 zh-CN、en-US 等别名
//	@Tags		account
//	@Accept		x-www-form-urlencoded
//	@Produce	json
//	@Param		language	formData	string	true	"Language"
//	@Success	200			{object}	SetLanguageOutput
//	@Failure	400			{object}	LegacyErrorOutput
//	@Router		/i18n/setlang/ [post]
func (h *APIHandler) SetLanguage(c *gin.Context) {
	lang, ok := i18n.ParseLang(c.PostForm("language"))
	if !ok {
		writeLegacyError(c, "unsupported language")
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     i18n.LangCookieName,
		Value:    string(lang),
		Path:     "/",
		Domain:   h.cfg.CookieDomain,
		MaxAge:   langCookieMaxAge,
		SameSite: http.SameSiteLaxMode,
	})
	c.JSON(http.StatusOK, SetLanguageOutput{Language: string(lang)})
}

func (h *APIHandler) personalCenterURL() string {
	if h.cfg.BkUserURL == "" {
		return ""
	}
	return strings.TrimRight(h.cfg.BkUserURL, "/") + "/personal-center"
}

// loginRedirectURL 返回未登录时跳转的登录页地址，c_url 为 bkms 对外的绝对地址。
// c_url 的站点与前缀只取自配置；请求路径已带 PublicPathPrefix 时视为网关未剥离前缀，不再重复拼接，
// 这要求业务路由本身不以 PublicPathPrefix 开头
func (h *APIHandler) loginRedirectURL(req *http.Request) (string, error) {
	login, err := url.Parse(h.cfg.LoginURL)
	if err != nil {
		return "", errors.Wrap(err, "parse login url")
	}
	login = login.JoinPath("plain/")

	reqPath := req.URL.EscapedPath()
	prefix := strings.TrimRight(h.cfg.PublicPathPrefix, "/")
	if prefix != "" && (reqPath == prefix || strings.HasPrefix(reqPath, prefix+"/")) {
		prefix = ""
	}
	callback, err := url.JoinPath(h.cfg.PublicBaseURL, prefix, reqPath)
	if err != nil {
		return "", errors.Wrap(err, "join login callback url")
	}
	if req.URL.RawQuery != "" {
		callback += "?" + req.URL.RawQuery
	}
	login.RawQuery = url.Values{"c_url": {callback}}.Encode()
	return login.String(), nil
}

func parseNeedNewToken(raw string) bool {
	value, err := strconv.ParseBool(raw)
	return err == nil && value
}

func writeLegacyError(c *gin.Context, message string) {
	// Account endpoints retain the legacy error shape for compatibility and may adopt bkms errors later.
	c.JSON(http.StatusBadRequest, LegacyErrorOutput{Message: message, Code: "1000"})
}
