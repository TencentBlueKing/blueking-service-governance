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

package i18n

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// LangCookieName 蓝鲸统一的语言 cookie
const LangCookieName = "blueking_language"

// Middleware 协商当前请求的语言并写入请求 ctx，需注册在会输出错误响应的中间件之前
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		lang := Negotiate(langCookie(c.Request), c.GetHeader("Accept-Language"))
		c.Request = c.Request.WithContext(WithLang(c.Request.Context(), lang))
		c.Next()
	}
}

// langCookie 返回请求中最后一个语言 cookie 的值
func langCookie(r *http.Request) string {
	cookies := r.CookiesNamed(LangCookieName)
	if len(cookies) == 0 {
		return ""
	}
	return cookies[len(cookies)-1].Value
}
