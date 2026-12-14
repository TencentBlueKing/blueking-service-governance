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

// Package releasestrategy 提供发布策略查询与解析能力
package releasestrategy

import (
	"context"
	"strings"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

// List 获取工作空间可用的发布策略列表。
func List(ctx context.Context, cli client.Client, workspaceID string) ([]client.ReleaseStrategy, error) {
	strategies, err := cli.ListReleaseStrategies(ctx, workspaceID)
	if err != nil {
		return nil, errors.Wrapf(err, "list release strategies for workspace %s", workspaceID)
	}
	return strategies, nil
}

// Resolve 将用户输入的策略 ID 或名称解析为发布策略。
// 输入为策略 ID（24 位十六进制 ObjectID）时直接查询详情，否则按名称精确匹配列表。
func Resolve(
	ctx context.Context, cli client.Client, workspaceID, input string,
) (*client.ReleaseStrategy, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, errors.New("release strategy ID or name is required")
	}

	if isStrategyID(input) {
		strategy, err := cli.GetReleaseStrategy(ctx, workspaceID, input)
		if err != nil {
			return nil, errors.Wrapf(err, "get release strategy %s in workspace %s", input, workspaceID)
		}
		return strategy, nil
	}

	strategies, err := List(ctx, cli, workspaceID)
	if err != nil {
		return nil, err
	}

	for i := range strategies {
		if strategies[i].Name == input {
			return &strategies[i], nil
		}
	}

	return nil, errors.Errorf("release strategy %q not found in workspace %s", input, workspaceID)
}

// isStrategyID 判断输入是否为策略 ID；服务端策略 ID 为 24 位十六进制 ObjectID。
func isStrategyID(input string) bool {
	if len(input) != 24 {
		return false
	}
	for _, char := range input {
		if (char < '0' || char > '9') &&
			(char < 'a' || char > 'f') &&
			(char < 'A' || char > 'F') {
			return false
		}
	}
	return true
}
