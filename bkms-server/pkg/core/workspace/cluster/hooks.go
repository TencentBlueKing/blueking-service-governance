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

package cluster

import (
	"context"
	"sync"

	"github.com/pkg/errors"
)

var (
	hooksMu              sync.RWMutex
	preRemoveHooksByName = map[string]PreRemoveHook{}
	preRemoveHookNames   []string
)

// PreRemoveHook 在集群从空间移除前执行，用于其他模块检查集群是否仍被自身使用。
//
// Remove 确认集群上没有环境后，按注册顺序串行执行所有 Hook；任意 Hook 返回错误时中止移除。
// 集群仍被使用时，Hook 应返回 *ClusterInUseError 或包装 ErrClusterInUse 的错误，以便映射为业务错误
type PreRemoveHook func(ctx context.Context, workspaceID, clusterID string) error

// RegisterPreRemoveHook 注册集群移除前 Hook，通常由进程 registry 在依赖初始化完成后调用。
// 相同 name 已存在时不覆盖旧 Hook，返回 false；首次注册成功返回 true
func RegisterPreRemoveHook(name string, hook PreRemoveHook) bool {
	hooksMu.Lock()
	defer hooksMu.Unlock()

	if _, ok := preRemoveHooksByName[name]; ok {
		return false
	}
	preRemoveHooksByName[name] = hook
	preRemoveHookNames = append(preRemoveHookNames, name)
	return true
}

// IsPreRemoveHookRegistered 返回指定名称的集群移除前 Hook 是否已注册
func IsPreRemoveHookRegistered(name string) bool {
	hooksMu.RLock()
	defer hooksMu.RUnlock()

	_, ok := preRemoveHooksByName[name]
	return ok
}

// ResetHooksForTest 清空所有集群 Hook 注册表，仅用于测试
func ResetHooksForTest() {
	hooksMu.Lock()
	defer hooksMu.Unlock()

	preRemoveHooksByName = map[string]PreRemoveHook{}
	preRemoveHookNames = nil
}

func runPreRemoveHooks(ctx context.Context, workspaceID, clusterID string) error {
	hooksMu.RLock()
	names := append([]string(nil), preRemoveHookNames...)
	hooks := make([]PreRemoveHook, len(names))
	for i, name := range names {
		hooks[i] = preRemoveHooksByName[name]
	}
	hooksMu.RUnlock()

	for i, name := range names {
		if err := hooks[i](ctx, workspaceID, clusterID); err != nil {
			return errors.Wrapf(err, "run workspace cluster pre-remove hook %s", name)
		}
	}
	return nil
}
