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

// Package rolloutstrategy 提供 rollout 策略（服务端发布策略）查询与解析能力
package rolloutstrategy

import (
	"context"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

// List 获取工作空间可用的 rollout 策略列表。
func List(ctx context.Context, cli client.Client, workspaceID string) ([]client.RolloutStrategy, error) {
	strategies, err := cli.ListRolloutStrategies(ctx, workspaceID)
	if err != nil {
		return nil, errors.Wrapf(err, "list rollout strategies for workspace %s", workspaceID)
	}
	return strategies, nil
}

// Resolve 将用户输入的策略 ID 或名称解析为 rollout 策略。
// 输入为策略 ID（MongoDB ObjectID）时直接查询详情，否则按名称精确匹配列表。
func Resolve(
	ctx context.Context, cli client.Client, workspaceID, input string,
) (*client.RolloutStrategy, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, errors.New("rollout strategy ID or name is required")
	}

	if isStrategyID(input) {
		strategy, err := cli.GetRolloutStrategy(ctx, workspaceID, input)
		if err != nil {
			return nil, errors.Wrapf(err, "get rollout strategy %s in workspace %s", input, workspaceID)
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

	return nil, errors.Errorf("rollout strategy %q not found in workspace %s", input, workspaceID)
}

// strategyIDValidator 复用 validator 实例，避免每次判断都重新构建。
var strategyIDValidator = validator.New()

// isStrategyID 判断输入是否为策略 ID；服务端策略 ID 为 MongoDB ObjectID（24 位小写十六进制）。
func isStrategyID(input string) bool {
	return strategyIDValidator.Var(input, "mongodb") == nil
}
