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

// Package generic 提供未配置专属 parser 的 Kubernetes 资源通用状态推导能力
package generic

import (
	"strings"

	"github.com/TencentBlueKing/gopkg/mapx"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sstatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status"
)

var (
	// negativeConditionTypes 通用负面条件：值为 True 时视为 Degraded
	negativeConditionTypes = map[string]bool{
		"Degraded": true,
		"Stalled":  true,
		"Failed":   true,
		"Error":    true,
		"Conflict": true,
	}

	// positiveConditionTypes 通用正向条件，需合并判断，不能用 Accepted=True 推断 Ready 已就绪。
	positiveConditionTypes = map[string]bool{
		"Ready":       true,
		"Available":   true,
		"Established": true,
		"Accepted":    true,
		"Programmed":  true,
		"Synced":      true,
		"Healthy":     true,
	}

	// progressingConditionTypes 通用进行中条件
	progressingConditionTypes = map[string]bool{
		"Progressing": true,
		"Reconciling": true,
	}
)

// Parse 基于 Kubernetes 通用元数据与 status 规范推导资源状态：
//  1. manifest 为 nil -> Unknown
//  2. 正在删除 -> Progressing
//  3. 无 status 或 status 为 nil/空对象 -> 纯声明式稳态资源（如 Role/RoleBinding/Webhook 等），返回 Healthy
//  4. status 非对象（如字符串/数组）-> 保守返回 Unknown
//  5. 有 status -> 先查负面/异常 condition，再查 observedGeneration 滞后，最后按正向 condition 或 status.phase 推导
//  6. 非空且无标准结构 -> 保守返回 Unknown
func Parse(manifest map[string]any) *k8sstatus.Result {
	if manifest == nil {
		return &k8sstatus.Result{Code: k8sstatus.Unknown}
	}

	obj := unstructured.Unstructured{Object: manifest}
	if obj.GetDeletionTimestamp() != nil {
		return &k8sstatus.Result{Code: k8sstatus.Progressing, Message: "resource is terminating"}
	}

	rawStatus, hasStatus, _ := unstructured.NestedFieldNoCopy(manifest, "status")
	if !hasStatus || rawStatus == nil {
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	}

	statusMap, isMap := rawStatus.(map[string]any)
	if !isMap {
		return &k8sstatus.Result{Code: k8sstatus.Unknown}
	}

	if len(statusMap) == 0 {
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	}

	metadataGen := obj.GetGeneration()
	observedGen := mapx.GetInt64(manifest, "status.observedGeneration")
	genLagging := metadataGen > 0 && observedGen > 0 && observedGen < metadataGen

	// 优先检查 conditions：若已出现 Degraded/Failed 等故障，不能被 observedGeneration 滞后掩盖
	condition := parseConditions(manifest, metadataGen, genLagging)
	if condition != nil && condition.Code != k8sstatus.Unknown {
		return condition
	}

	if genLagging {
		return &k8sstatus.Result{
			Code:    k8sstatus.Progressing,
			Message: "observedGeneration has not caught up with metadata.generation",
		}
	}

	// 就绪条件明确为 Unknown 时，Running 等不能证明健康，但仍要保留 Failed、Pending 等信号。
	phase := parsePhase(mapx.GetStr(manifest, "status.phase"))
	if condition != nil && phase.Code == k8sstatus.Healthy {
		return condition
	}

	return phase
}

// conditionSignals 汇总一轮 conditions 扫描得到的判定线索。
type conditionSignals struct {
	hasPositiveTrue    bool
	hasPositiveUnknown bool
	hasStalePositive   bool
	positiveFalseCond  map[string]any
	reconcilingCond    map[string]any
	progressingCond    map[string]any
}

// parseConditions 从标准 metav1.Condition 列表中推导综合状态；无有效条件时返回 nil。
func parseConditions(manifest map[string]any, metadataGen int64, genLagging bool) *k8sstatus.Result {
	rawConditions := mapx.GetList(manifest, "status.conditions")
	if len(rawConditions) == 0 {
		return nil
	}

	signals, degraded := scanConditions(rawConditions, metadataGen)
	if degraded != nil {
		return degraded
	}
	return resolveConditionSignals(signals, genLagging)
}

// scanConditions 扫描 conditions：负面条件直接返回 Degraded，其余线索留给后续汇总。
func scanConditions(rawConditions []any, metadataGen int64) (conditionSignals, *k8sstatus.Result) {
	var signals conditionSignals
	for _, item := range rawConditions {
		cond, ok := item.(map[string]any)
		if !ok {
			continue
		}

		condType := mapx.GetStr(cond, "type")
		condStatus := mapx.GetStr(cond, "status")

		// 负面条件优先短路，直接标记 Degraded
		if negativeConditionTypes[condType] && condStatus == "True" {
			return signals, &k8sstatus.Result{
				Code:    k8sstatus.Degraded,
				Message: k8sstatus.CombineMessage(mapx.GetStr(cond, "reason"), mapx.GetStr(cond, "message")),
			}
		}

		if condType == "Reconciling" && condStatus == "True" && signals.reconcilingCond == nil {
			signals.reconcilingCond = cond
		} else if progressingConditionTypes[condType] && condStatus == "True" && signals.progressingCond == nil {
			signals.progressingCond = cond
		}

		if !positiveConditionTypes[condType] {
			continue
		}

		condObservedGen := mapx.GetInt64(cond, "observedGeneration")
		// 正向条件自带 observedGeneration 且落后于当前代次时，无论 True/False 都属于过期结论
		if metadataGen > 0 && condObservedGen > 0 && condObservedGen < metadataGen {
			signals.hasStalePositive = true
			continue
		}

		switch condStatus {
		case "True":
			signals.hasPositiveTrue = true
		case "Unknown":
			signals.hasPositiveUnknown = true
		case "False":
			if signals.positiveFalseCond == nil {
				signals.positiveFalseCond = cond
			}
		}
	}
	return signals, nil
}

// resolveConditionSignals 按既有优先级把扫描线索收敛成综合状态。
func resolveConditionSignals(signals conditionSignals, genLagging bool) *k8sstatus.Result {
	if signals.positiveFalseCond != nil {
		msg := k8sstatus.CombineMessage(
			mapx.GetStr(signals.positiveFalseCond, "reason"),
			mapx.GetStr(signals.positiveFalseCond, "message"),
		)
		// 同时存在 Reconciling/Progressing=True 或代次滞后说明仍在收敛，归为 Progressing
		if signals.reconcilingCond != nil || signals.progressingCond != nil || genLagging {
			return &k8sstatus.Result{Code: k8sstatus.Progressing, Message: msg}
		}
		return &k8sstatus.Result{Code: k8sstatus.Degraded, Message: msg}
	}

	// 明确的 Reconciling=True 表示控制器正在调谐，优先于旧的就绪态
	if signals.reconcilingCond != nil {
		return &k8sstatus.Result{
			Code: k8sstatus.Progressing,
			Message: k8sstatus.CombineMessage(
				mapx.GetStr(signals.reconcilingCond, "reason"),
				mapx.GetStr(signals.reconcilingCond, "message"),
			),
		}
	}

	if genLagging || signals.hasStalePositive {
		return &k8sstatus.Result{
			Code:    k8sstatus.Progressing,
			Message: "observedGeneration has not caught up with metadata.generation",
		}
	}

	// 部分 Deployment 风格 CR 稳态时同时保持 Available=True 与 Progressing=True，此处不应误报为进行中
	if signals.hasPositiveTrue && !signals.hasPositiveUnknown {
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	}

	if signals.progressingCond != nil {
		return &k8sstatus.Result{
			Code: k8sstatus.Progressing,
			Message: k8sstatus.CombineMessage(
				mapx.GetStr(signals.progressingCond, "reason"),
				mapx.GetStr(signals.progressingCond, "message"),
			),
		}
	}

	if signals.hasPositiveUnknown {
		return &k8sstatus.Result{Code: k8sstatus.Unknown}
	}

	return nil
}

// parsePhase 仅按常见 phase 的约定推断状态，含义不同的资源由专属 parser 处理。
func parsePhase(phase string) *k8sstatus.Result {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "active", "running", "bound", "ready", "succeeded", "available", "healthy":
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	case "pending", "creating", "terminating", "progressing", "reconciling":
		return &k8sstatus.Result{Code: k8sstatus.Progressing}
	case "failed", "error", "lost", "degraded":
		return &k8sstatus.Result{Code: k8sstatus.Degraded, Message: phase}
	default:
		return &k8sstatus.Result{Code: k8sstatus.Unknown}
	}
}
