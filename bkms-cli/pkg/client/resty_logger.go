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

package client

import (
	"fmt"
	"log/slog"
)

// restySlogLogger 将 resty 内部日志转发到 slog 的 debug 级别，
// 请求详情由 logResponse 与 CLI 统一错误出口负责展示。
type restySlogLogger struct{}

// Errorf 输出 resty 错误日志
func (restySlogLogger) Errorf(format string, v ...any) {
	slog.Debug(fmt.Sprintf("resty: "+format, v...))
}

// Warnf 输出 resty 警告日志
func (restySlogLogger) Warnf(format string, v ...any) {
	slog.Debug(fmt.Sprintf("resty: "+format, v...))
}

// Debugf 输出 resty 调试日志
func (restySlogLogger) Debugf(format string, v ...any) {
	slog.Debug(fmt.Sprintf("resty: "+format, v...))
}
