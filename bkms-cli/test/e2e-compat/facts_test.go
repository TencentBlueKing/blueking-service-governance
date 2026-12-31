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

package e2ecompat_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// factNames fact 命令支持的资源名。
var factNames = []string{"cluster-id", "dashboard-uid", "component-name", "running-instance"}

// facts 测试环境中已有资源与前置条件，首次使用时用被测版本查询一次，所有脚本共享。
// 资源不存在属于环境前置条件缺失，脚本用对应条件跳过；查询本身失败则判失败。
type facts struct {
	r *runner

	clusterOnce sync.Once
	clusterID   string
	clusterErr  error

	monitorOnce  sync.Once
	monitorReady bool
	dashboardUID string
	monitorErr   error

	componentOnce sync.Once
	componentName string
	componentErr  error

	instanceOnce sync.Once
	instanceID   string
	instanceErr  error
}

// condition 支持的前置条件：
//   - monitor-ready：工作空间已配置监控项目（BkMonitorProjectID 非空）
//   - has-dashboard：工作空间下有可绑定的 dashboard
//   - has-component：工作空间下有可引用的组件实例
//   - has-running-instance：BKMS_APP_ID 在 BKMS_ENV_NAME 已部署且有 Running 实例
func (f *facts) condition(cond string) (bool, error) {
	switch cond {
	case "monitor-ready":
		f.monitorOnce.Do(f.loadMonitor)
		return f.monitorReady, f.monitorErr
	case "has-dashboard":
		f.monitorOnce.Do(f.loadMonitor)
		return f.dashboardUID != "", f.monitorErr
	case "has-component":
		f.componentOnce.Do(f.loadComponent)
		return f.componentName != "", f.componentErr
	case "has-running-instance":
		f.instanceOnce.Do(f.loadInstance)
		return f.instanceID != "", f.instanceErr
	default:
		return false, fmt.Errorf("unknown condition %q", cond)
	}
}

// value 返回 fact 命令请求的资源值，不存在时报错。
func (f *facts) value(name string) (string, error) {
	var val string
	var err error
	switch name {
	case "cluster-id":
		f.clusterOnce.Do(f.loadCluster)
		val, err = f.clusterID, f.clusterErr
	case "dashboard-uid":
		f.monitorOnce.Do(f.loadMonitor)
		val, err = f.dashboardUID, f.monitorErr
	case "component-name":
		f.componentOnce.Do(f.loadComponent)
		val, err = f.componentName, f.componentErr
	case "running-instance":
		f.instanceOnce.Do(f.loadInstance)
		val, err = f.instanceID, f.instanceErr
	default:
		return "", fmt.Errorf("unknown fact, want one of %s", strings.Join(factNames, ", "))
	}
	if err == nil && val == "" {
		err = errors.New("not available in test environment; guard it with the matching condition")
	}
	return val, err
}

// loadCluster 优先取 BKMS_CLUSTER_ID，否则从被测环境详情解析，避免写死真实集群 ID。
func (f *facts) loadCluster() {
	if id := f.r.ctx.cfg.ClusterID; id != "" {
		f.clusterID = id
		return
	}
	envName := f.r.ctx.cfg.EnvName
	out, combined, err := f.r.cli("env", "get", "--env", envName, "-o", "json")
	if err != nil {
		f.clusterErr = fmt.Errorf("bkms-cli env get --env %s: %w\n%s", envName, err, combined)
		return
	}
	var payload struct {
		Cluster struct {
			ClusterID string `json:"clusterID"`
		} `json:"cluster"`
	}
	if err = json.Unmarshal([]byte(out), &payload); err != nil || payload.Cluster.ClusterID == "" {
		f.clusterErr = fmt.Errorf("cannot resolve cluster ID from env %s:\n%s", envName, combined)
		return
	}
	f.clusterID = payload.Cluster.ClusterID
}

// loadMonitor 查询工作空间 dashboard；监控项目未配置时服务端返回 bkMonitorProjectID is empty。
func (f *facts) loadMonitor() {
	out, combined, err := f.r.cli("workspace", "dashboard", "list", "-o", "json")
	if err != nil {
		if monitorNotReady(combined) {
			return
		}
		f.monitorErr = fmt.Errorf("bkms-cli workspace dashboard list: %w\n%s", err, combined)
		return
	}
	f.monitorReady = true
	items, err := jsonArray(out)
	if err != nil {
		f.monitorErr = fmt.Errorf("workspace dashboard list: %w", err)
		return
	}
	f.dashboardUID = firstString(items, "uid")
}

// loadComponent 查询工作空间下第一个组件实例名。
func (f *facts) loadComponent() {
	out, combined, err := f.r.cli("workspace", "component", "list", "-o", "json")
	if err != nil {
		f.componentErr = fmt.Errorf("bkms-cli workspace component list: %w\n%s", err, combined)
		return
	}
	items, err := jsonArrayOrNull(out)
	if err != nil {
		f.componentErr = fmt.Errorf("workspace component list: %w", err)
		return
	}
	f.componentName = firstString(items, "name")
}

// loadInstance 查询 BKMS_APP_ID 在 BKMS_ENV_NAME 的第一个 Running 实例；未部署时服务端返回 404 deploy record not found。
func (f *facts) loadInstance() {
	cfg := f.r.ctx.cfg
	out, combined, err := f.r.cli("app", "instance", "list", "--app", cfg.AppID, "--env", cfg.EnvName, "-o", "json")
	if err != nil {
		if strings.Contains(combined, "[404]") && strings.Contains(combined, "deploy record not found") {
			return
		}
		f.instanceErr = fmt.Errorf("bkms-cli app instance list: %w\n%s", err, combined)
		return
	}
	items, err := jsonArrayOrNull(out)
	if err != nil {
		f.instanceErr = fmt.Errorf("app instance list: %w", err)
		return
	}
	for _, item := range items {
		inst, _ := item.(map[string]any)
		if id, _ := inst["id"].(string); id != "" && inst["status"] == "Running" {
			f.instanceID = id
			return
		}
	}
}

// monitorNotReady 判断是否为工作空间未配置监控项目（BkMonitorProjectID 为空）的错误。
func monitorNotReady(out string) bool {
	if !strings.Contains(out, "bkMonitorProjectID is empty") {
		return false
	}
	return strings.Contains(out, "[500]") || strings.Contains(out, "[400]")
}

// jsonArray 解析 JSON 数组，null 也判失败。
func jsonArray(out string) ([]any, error) {
	var data any
	if err := json.Unmarshal([]byte(out), &data); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w\n%s", err, out)
	}
	items, ok := data.([]any)
	if !ok {
		return nil, fmt.Errorf("expected JSON array, got:\n%s", out)
	}
	return items, nil
}

// jsonArrayOrNull 解析 JSON 数组，null 视为空数组。
func jsonArrayOrNull(out string) ([]any, error) {
	if strings.TrimSpace(out) == "null" {
		return nil, nil
	}
	return jsonArray(out)
}

// firstString 返回数组中第一个对象的非空字符串字段。
func firstString(items []any, key string) string {
	for _, item := range items {
		obj, _ := item.(map[string]any)
		if v, _ := obj[key].(string); v != "" {
			return v
		}
	}
	return ""
}
