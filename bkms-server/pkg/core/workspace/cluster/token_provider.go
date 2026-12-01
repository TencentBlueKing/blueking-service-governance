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

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// TokenProvider 为集群 API 提供访问集群使用的 Token，是集群 API 获取 Token 的唯一入口。
//
// 涉及的模型：cluster_tokens、workspace_clusters
type TokenProvider struct {
	tokens   *TokenStore
	clusters *WorkspaceClusterStore
}

// NewTokenProvider 创建 TokenProvider
func NewTokenProvider(db *mongo.Database) *TokenProvider {
	return &TokenProvider{tokens: store.Of(db, TokenMeta), clusters: store.Of(db, WorkspaceClusterMeta)}
}

// GetToken 返回空间访问集群 API 使用的 Token：clusterTokenSource 为 platform 时返回平台 Token；
// 为 workspace 时返回空间为集群分配的 Token，集群未接入时返回 ErrClusterNotRegistered，不回退平台 Token。
// 配置未初始化时返回错误
func (p *TokenProvider) GetToken(ctx context.Context, workspaceID, clusterID string) (string, error) {
	if config.G == nil {
		return "", errors.New("config is not initialized")
	}
	if !config.WorkspaceClusterTokensEnabled() {
		return config.G.BCS.Token, nil
	}
	wc, err := getRegisteredCluster(ctx, p.clusters, workspaceID, clusterID)
	if err != nil {
		return "", err
	}
	objID, err := bson.ObjectIDFromHex(wc.TokenID)
	if err != nil {
		return "", errors.Wrapf(err, "invalid token id %q of cluster %s", wc.TokenID, clusterID)
	}
	t, err := p.tokens.Get(ctx, store.Combine(InWorkspace(workspaceID), store.ByID(objID)))
	if err != nil {
		return "", errors.Wrapf(err, "get token of cluster %s in workspace %s", clusterID, workspaceID)
	}
	return t.Token, nil
}
