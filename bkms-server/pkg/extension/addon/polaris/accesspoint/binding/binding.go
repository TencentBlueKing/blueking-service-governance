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

// Package binding 定义集群与北极星接入点的绑定。
//
// 只依赖存储层：accesspoint 经 core/app 间接依赖 core/env，core/env 又依赖空间集群包，
// 空间集群移除集群时需要查询绑定，只能依赖本包而不能依赖 accesspoint
package binding

import (
	"time"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var (
	// ErrNotFound 集群绑定记录不存在
	ErrNotFound = errors.New("polaris cluster binding not found")
	// ErrExists 空间内该集群已有绑定记录
	ErrExists = errors.New("polaris cluster binding already exists")
)

// ClusterBinding 集群与北极星接入点的绑定，一个空间内每个集群至多绑定一个接入点
type ClusterBinding struct {
	ID bson.ObjectID `bson:"_id,omitempty"`
	// TenantID 所属租户，由 store 层自动写入
	TenantID string `json:"-" bson:"tenantID"`
	// WorkspaceID 所属工作空间 ID
	WorkspaceID string `bson:"workspaceID"`
	// ClusterID BCS 集群 ID
	ClusterID string `bson:"clusterID"`
	// AccessPointID 绑定的空间自建接入点 ID。允许绑定时平台托管接入点不可用，因此这里不会是平台托管接入点的 ID
	AccessPointID string `bson:"accessPointID"`

	Creator   string    `bson:"creator"`
	CreatedAt time.Time `bson:"createdAt"`
	Updater   string    `bson:"updater"`
	UpdatedAt time.Time `bson:"updatedAt"`
}

// Store 集群绑定存储
type Store = store.GenericStore[ClusterBinding]

// Meta 集群绑定的存储元数据。
//
// 索引（由 golang-migrate 维护）：
// - 唯一：workspaceID + clusterID，约束空间内一个集群至多绑定一个接入点；不做跨空间唯一
// - workspaceID + accessPointID：列出、统计接入点绑定的集群
var Meta = store.Meta[ClusterBinding]{
	Collection:   "polaris_cluster_bindings",
	TenantScoped: true,
	NotFound:     ErrNotFound,
	Duplicate:    ErrExists,
}

// InWorkspace 匹配空间内的绑定
func InWorkspace(workspaceID string) store.Opt {
	return store.Where("workspaceID", workspaceID)
}

// ByCluster 匹配空间内指定集群的绑定
func ByCluster(workspaceID, clusterID string) store.Opt {
	return store.Combine(InWorkspace(workspaceID), store.Where("clusterID", clusterID))
}

// ByAccessPoint 匹配空间内指定接入点的绑定
func ByAccessPoint(workspaceID, accessPointID string) store.Opt {
	return store.Combine(InWorkspace(workspaceID), store.Where("accessPointID", accessPointID))
}
