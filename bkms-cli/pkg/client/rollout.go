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

// Package client provides rollout strategy and rollout (batch release) related types
package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/pkg/errors"
)

// rollout 手动操作，取值与服务端 batch-release/operations 接口的 action 一致
const (
	// RolloutActionContinue 继续发布
	RolloutActionContinue = "continue"
	// RolloutActionPause 暂停发布
	RolloutActionPause = "pause"
	// RolloutActionBackward 回退上一批
	RolloutActionBackward = "backward"
	// RolloutActionSkip 跳过剩余批次
	RolloutActionSkip = "skip"
	// RolloutActionRollback 回滚
	RolloutActionRollback = "rollback"
)

// RolloutStrategyBatch rollout 策略中的一个批次
type RolloutStrategyBatch struct {
	// Target 本批"累计更新到"的实例数：正整数（如 "1"）或百分比（如 "25%"）
	Target string `json:"target" yaml:"target"`
	// PauseMode 本批完成后的暂停方式：none / duration / permanent
	PauseMode string `json:"pauseMode" yaml:"pauseMode"`
	// PauseSeconds 定时暂停时长（秒），仅 PauseMode 为 duration 时有效
	PauseSeconds int `json:"pauseSeconds" yaml:"pauseSeconds"`
}

// RolloutStrategy 空间级 rollout 策略（服务端 API 为 release-strategies，平台页面称为「发布策略」）
type RolloutStrategy struct {
	// ID 策略 ID
	ID string `json:"id" yaml:"id"`
	// IsBuiltin 是否为平台内置策略：内置策略所有空间可见且不可修改、删除
	IsBuiltin bool `json:"isBuiltin" yaml:"isBuiltin"`
	// WorkspaceID 所属工作空间 ID
	WorkspaceID string `json:"workspaceID" yaml:"workspaceID"`
	// Name 策略名称
	Name string `json:"name" yaml:"name"`
	// Description 策略描述
	Description string `json:"description" yaml:"description"`
	// Batches 批次列表
	Batches []RolloutStrategyBatch `json:"batches" yaml:"batches"`
	// Creator 创建人
	Creator string `json:"creator" yaml:"creator"`
	// CreatedAt 创建时间，内置策略可能为空
	CreatedAt *time.Time `json:"createdAt" yaml:"createdAt"`
	// Updater 最近更新人
	Updater string `json:"updater" yaml:"updater"`
	// UpdatedAt 最近更新时间
	UpdatedAt *time.Time `json:"updatedAt" yaml:"updatedAt"`
}

// RolloutProgress 部署记录的 rollout（分批发布）进度
type RolloutProgress struct {
	// DeployID 部署记录 ID
	DeployID string `json:"deployID" yaml:"deployID"`
	// Status 部署记录状态：deploying 分批发布中 / deployed 已部署 / rolled-back 已回滚 / failed 等
	Status string `json:"status" yaml:"status"`
	// StrategyID 发起时的策略 ID（快照）
	StrategyID string `json:"strategyID" yaml:"strategyID"`
	// StrategyName 发起时的策略名称（快照）
	StrategyName string `json:"strategyName" yaml:"strategyName"`
	// Batches 下发时的批次（快照）
	Batches []RolloutStrategyBatch `json:"batches" yaml:"batches"`
	// CurrentBatchIndex 当前批次序号，从 0 开始，-1 表示回滚；尚未进入批次或全部批次已走完时为 null
	CurrentBatchIndex *int64 `json:"currentBatchIndex" yaml:"currentBatchIndex"`
	// BatchPhase 当前批次状态：pending / updating / timed-paused / manual-paused / completed
	BatchPhase string `json:"batchPhase" yaml:"batchPhase"`
	// RolloutPhase Rollout 原始 phase
	RolloutPhase string `json:"rolloutPhase" yaml:"rolloutPhase"`
	// Message Rollout 提示信息，批次出错时为出错原因
	Message string `json:"message" yaml:"message"`
	// PauseStartTime 当前批次暂停开始时间，未暂停时为 null
	PauseStartTime *time.Time `json:"pauseStartTime" yaml:"pauseStartTime"`
	// UpdatedReplicas 已更新为新版本的实例数
	UpdatedReplicas int32 `json:"updatedReplicas" yaml:"updatedReplicas"`
	// Replicas 总实例数
	Replicas int32 `json:"replicas" yaml:"replicas"`
	// OldImageTag 旧镜像标签
	OldImageTag string `json:"oldImageTag" yaml:"oldImageTag"`
	// NewImageTag 新镜像标签
	NewImageTag string `json:"newImageTag" yaml:"newImageTag"`
	// WorkloadUpdateRevision 新版本工作负载 revision
	WorkloadUpdateRevision string `json:"workloadUpdateRevision" yaml:"workloadUpdateRevision"`
	// WorkloadCurrentRevision 旧版本工作负载 revision
	WorkloadCurrentRevision string `json:"workloadCurrentRevision" yaml:"workloadCurrentRevision"`
}

// ListRolloutStrategiesRespData 获取 rollout 策略列表返回数据
type ListRolloutStrategiesRespData struct {
	Data []RolloutStrategy `json:"data"`
}

// GetRolloutStrategyRespData 获取 rollout 策略详情返回数据
type GetRolloutStrategyRespData struct {
	Data *RolloutStrategy `json:"data"`
}

// GetRolloutProgressRespData 获取 rollout 进度返回数据
type GetRolloutProgressRespData struct {
	Data *RolloutProgress `json:"data"`
}

// ListRolloutStrategies 获取工作空间可用的 rollout 策略列表
func (c *SvcBasedClient) ListRolloutStrategies(
	ctx context.Context, workspaceID string,
) ([]RolloutStrategy, error) {
	var respData ListRolloutStrategiesRespData
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/workspaces/%s/release-strategies",
		url.PathEscape(workspaceID),
	)

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, errors.Wrap(err, "list rollout strategies request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list rollout strategies")
	}

	return respData.Data, nil
}

// GetRolloutStrategy 获取 rollout 策略详情
func (c *SvcBasedClient) GetRolloutStrategy(
	ctx context.Context, workspaceID, strategyID string,
) (*RolloutStrategy, error) {
	var respData GetRolloutStrategyRespData
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/workspaces/%s/release-strategies/%s",
		url.PathEscape(workspaceID),
		url.PathEscape(strategyID),
	)

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, errors.Wrap(err, "get rollout strategy request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get rollout strategy")
	}
	if respData.Data == nil {
		return nil, errors.New("get rollout strategy returned empty data")
	}

	return respData.Data, nil
}

// GetRolloutProgress 获取应用环境/泳道最新部署的 rollout 进度。
// 没有部署记录或最新记录不是 rollout 时返回 nil, nil。
func (c *SvcBasedClient) GetRolloutProgress(
	ctx context.Context, appID, envName, trafficLaneName string,
) (*RolloutProgress, error) {
	var respData GetRolloutProgressRespData
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/batch-release",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	resp, err := c.cli.R().
		SetContext(ctx).
		SetQueryParam("trafficLaneName", trafficLaneName).
		SetResult(&respData).
		Get(path)
	if err != nil {
		return nil, errors.Wrap(err, "get rollout progress request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get rollout progress")
	}
	if respData.Data == nil {
		// 表示没有部署记录或最新记录不是 rollout
		return nil, nil //nolint:nilnil // 空结果不是错误
	}

	return respData.Data, nil
}

// OperateRollout 对进行中的 rollout 执行操作
func (c *SvcBasedClient) OperateRollout(
	ctx context.Context, appID, envName, trafficLaneName, action string,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/batch-release/operations",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	body := map[string]any{
		"trafficLaneName": trafficLaneName,
		"action":          action,
	}

	resp, err := c.noRetryCli.R().SetContext(ctx).SetBody(body).Post(path)
	if err != nil {
		return errors.Wrap(err, "operate rollout request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "operate rollout")
	}

	return nil
}
