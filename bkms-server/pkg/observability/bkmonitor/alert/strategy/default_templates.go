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

package strategy

import (
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
)

// builtinStrategyMetrics the map for built-in monitor metric bound to a strategy code.
var builtinStrategyMetrics = map[string]string{
	"cpu_request_usage_high":    "container_cpu_usage_seconds_total",
	"memory_request_usage_high": "container_memory_working_set_bytes",
	"pod_restart_frequent":      "kube_pod_container_status_restarts_total",
	"cpu_limit_usage_high":      "container_cpu_usage_seconds_total",
	"memory_limit_usage_high":   "container_memory_working_set_bytes",
}

// defaultTemplates 定义应用创建后自动初始化的默认告警模板。
// 这里只放“应用创建后自动初始化”的默认模板，不等于系统支持创建的全部策略类型。
var defaultTemplates = []DefaultTemplate{
	// CPU Limit 使用率高：用于发现接近 CPU 限流的 Pod。
	{
		StrategyCode:       "cpu_limit_usage_high",
		DisplayName:        "CPU 使用率过高",
		DisplayNameMsg:     i18n.Msg("High CPU usage"),
		MonitorMetric:      "container_cpu_usage_seconds_total",
		Severity:           AlertSeverityWarning,
		Threshold:          ThresholdConfig{Method: "gte", Value: 80},
		TriggerCondition:   TriggerCondition{Count: 3, CheckWindow: 5},
		RecoverCondition:   RecoverCondition{CheckWindow: 5},
		EffectiveTimeRange: EffectiveTimeRange{StartTime: "00:00:00", EndTime: "23:59:59"},
	},
	// 内存 Limit 使用率高：用于发现接近 OOM Kill 的 Pod。
	{
		StrategyCode:       "memory_limit_usage_high",
		DisplayName:        "内存使用率过高",
		DisplayNameMsg:     i18n.Msg("High memory usage"),
		MonitorMetric:      "container_memory_working_set_bytes",
		Severity:           AlertSeverityWarning,
		Threshold:          ThresholdConfig{Method: "gte", Value: 80},
		TriggerCondition:   TriggerCondition{Count: 2, CheckWindow: 5},
		RecoverCondition:   RecoverCondition{CheckWindow: 5},
		EffectiveTimeRange: EffectiveTimeRange{StartTime: "00:00:00", EndTime: "23:59:59"},
	},
	// 容器异常重启：统计观察窗口内的重启增量，避免直接比较累计 counter。
	{
		StrategyCode:       "pod_restart_frequent",
		DisplayName:        "容器异常重启",
		DisplayNameMsg:     i18n.Msg("Abnormal container restarts"),
		MonitorMetric:      "kube_pod_container_status_restarts_total",
		Severity:           AlertSeverityWarning,
		Threshold:          ThresholdConfig{Method: "gte", Value: 3},
		TriggerCondition:   TriggerCondition{Count: 1, CheckWindow: 5},
		RecoverCondition:   RecoverCondition{CheckWindow: 10},
		EffectiveTimeRange: EffectiveTimeRange{StartTime: "00:00:00", EndTime: "23:59:59"},
	},
}

// MonitorMetricForStrategyCode returns the built-in monitor metric bound to a strategy code.
func MonitorMetricForStrategyCode(strategyCode string) string {
	return builtinStrategyMetrics[strategyCode]
}

// DefaultDisplayNameMsg 名称等于某条默认告警策略的默认名称（即未改名）时，返回其英文原文，供展示时按语言翻译
func DefaultDisplayNameMsg(storedName string) (i18n.Msg, bool) {
	tmpl, ok := lo.Find(defaultTemplates, func(t DefaultTemplate) bool { return t.DisplayName == storedName })
	return tmpl.DisplayNameMsg, ok
}

// defaultDisplayNameVariants 返回默认名称及其在各语言下的展示名称
func defaultDisplayNameVariants(tmpl DefaultTemplate) []string {
	return lo.Uniq(append(i18n.Translations(tmpl.DisplayNameMsg), tmpl.DisplayName))
}

// displayNameConflictCandidates 返回重名检查需要比对的名称：名称是某条默认策略在任一语言下的名称时，
// 返回该默认策略的全部名称，避免同一应用在某个语言下出现两条同名策略
func displayNameConflictCandidates(displayName string) []string {
	for _, tmpl := range defaultTemplates {
		if names := defaultDisplayNameVariants(tmpl); lo.Contains(names, displayName) {
			return names
		}
	}
	return []string{displayName}
}

// normalizeUpdateDisplayName 未改名的默认策略提交了默认名称在其他语言下的写法时保持原名称，
// 避免非中文用户不改名直接保存时改掉库里和远端的策略名称
func normalizeUpdateDisplayName(currentName, nextName string) string {
	tmpl, ok := lo.Find(defaultTemplates, func(t DefaultTemplate) bool { return t.DisplayName == currentName })
	if ok && lo.Contains(defaultDisplayNameVariants(tmpl), nextName) {
		return currentName
	}
	return nextName
}
