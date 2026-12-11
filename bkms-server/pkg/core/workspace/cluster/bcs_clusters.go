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
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

// listProjectClusters 列出 BCS 项目下的全部集群（含共享集群），项目为空时返回空列表
func listProjectClusters(ctx context.Context, bcsProjectID string) ([]bcs.Cluster, error) {
	if bcsProjectID == "" {
		return nil, nil
	}
	// 调用方已检查空间权限，项目取自空间记录，用平台级虚拟账号查询
	client, err := bcs.New(platformaccount.MustGetCaller(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "init bcs client")
	}
	clusters, err := client.ListClustersByProject(ctx, bcsProjectID)
	if err != nil {
		return nil, errors.Wrapf(err, "list clusters of bcs project %s", bcsProjectID)
	}
	return clusters, nil
}

// projectClustersByID 返回 BCS 项目下指定的集群，任一集群不属于项目时返回 ErrClusterNotInProject
func projectClustersByID(
	ctx context.Context, bcsProjectID string, clusterIDs []string,
) (map[string]bcs.Cluster, error) {
	clusters, err := listProjectClusters(ctx, bcsProjectID)
	if err != nil {
		return nil, err
	}
	byID := lo.KeyBy(clusters, func(c bcs.Cluster) string { return c.ID })
	missing := lo.Reject(clusterIDs, func(id string, _ int) bool { _, ok := byID[id]; return ok })
	if len(missing) > 0 {
		return nil, errors.Wrapf(ErrClusterNotInProject, "clusters %v, bcs project %q", missing, bcsProjectID)
	}
	return byID, nil
}
