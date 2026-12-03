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

package binding

import (
	"context"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// CheckClusterBindingHookName 是集群移除前检查北极星绑定的 Hook 注册名
const CheckClusterBindingHookName = "polaris.check_cluster_binding"

// RegisterPreRemoveHooks 注册北极星模块的空间集群移除前 Hook
func RegisterPreRemoveHooks(db *mongo.Database) {
	cluster.RegisterPreRemoveHook(CheckClusterBindingHookName, NewCheckClusterBindingHook(db))
}

// NewCheckClusterBindingHook 创建一个在集群移除前检查北极星绑定的 Hook：
// 集群仍绑定接入点时返回 *cluster.ClusterInUseError，需先在北极星集群绑定中解绑，避免留下悬空的绑定
func NewCheckClusterBindingHook(db *mongo.Database) cluster.PreRemoveHook {
	bindings := store.Of(db, accesspoint.BindingMeta)
	return func(ctx context.Context, workspaceID, clusterID string) error {
		bound, err := bindings.Exists(ctx, accesspoint.ByCluster(workspaceID, clusterID))
		if err != nil {
			return errors.Wrapf(err, "check polaris binding of cluster %s in workspace %s", clusterID, workspaceID)
		}
		if bound {
			return &cluster.ClusterInUseError{PolarisBound: true}
		}
		return nil
	}
}
