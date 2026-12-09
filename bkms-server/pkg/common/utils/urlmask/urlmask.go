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

// Package urlmask 脱敏 URL 中的敏感参数
package urlmask

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	// Masked 敏感值的占位符
	Masked = "***"
	// maxQueryLen 脱敏后 query 的最大长度
	maxQueryLen = 1024
)

// sensitiveTerms 参数名包含任一片段即视为敏感，不区分大小写
var sensitiveTerms = []string{
	"auth", "bearer", "credentials", "csrf", "identity", "jwt", "key", "passwd", "password",
	"pwd", "saml", "secret", "session", "sid", "sso", "token", "xsrf",
	"ticket", "credential",
}

// Query 脱敏 query 中敏感参数的值，其余部分保持顺序与编码，超长时截断。
func Query(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	parts := strings.Split(rawQuery, "&")
	for i, part := range parts {
		key, _, hasValue := strings.Cut(part, "=")
		if !hasValue {
			continue
		}
		if shouldMask(key, part) {
			parts[i] = key + "=" + Masked
		}
	}
	masked := strings.Join(parts, "&")
	return TruncateUTF8(masked, maxQueryLen)
}

// URL 脱敏 url 的查询参数，并丢弃用户信息与片段；无法解析时返回 Masked。
func URL(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return Masked
	}
	u.User = nil
	u.Fragment = ""
	u.RawFragment = ""
	u.RawQuery = Query(u.RawQuery)
	return u.String()
}

// shouldMask 判断 query 片段的值是否需要脱敏。
func shouldMask(rawKey, part string) bool {
	// 分号可能被当作参数分隔符，此时参数名不可信
	if strings.Contains(part, ";") {
		return true
	}
	key, err := url.QueryUnescape(rawKey)
	if err != nil {
		// 解码失败时无法判断参数名，保守脱敏
		return true
	}
	return isSensitiveKey(key)
}

// isSensitiveKey 参数名是否包含敏感片段
func isSensitiveKey(key string) bool {
	key = strings.ToLower(key)
	for _, term := range sensitiveTerms {
		if strings.Contains(key, term) {
			return true
		}
	}
	return false
}

// TruncateUTF8 按字节截断，不切断多字节 UTF-8 字符。
func TruncateUTF8(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	end := maxLen
	// 截断点落在字符中间时回退到起始字节
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}
