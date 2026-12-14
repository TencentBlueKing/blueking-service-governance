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

// Package instance events.go 提供应用环境事件查询相关业务逻辑
package instance

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/stringx"
)

// allowedEventLevels 后端支持的事件级别过滤值。
var allowedEventLevels = []string{"Normal", "Warning"}

// EventsOptions 查询环境事件命令选项。
type EventsOptions struct {
	AppID   string `validate:"required"`
	EnvName string `validate:"required"`
	// InstanceIDs 实例 ID 列表，仅查询这些 Pod 的事件。
	InstanceIDs []string `validate:"required,min=1,dive,required"`
	// Level 事件级别过滤，可选值：Normal, Warning。
	Level string
	// Limit 最多返回条数，<=0 表示拉取全部。
	Limit int
}

// Validate 校验事件查询参数。
func (o *EventsOptions) Validate() error {
	stringx.TrimSpaceRecursive(reflect.ValueOf(o))
	if err := validator.New().Struct(o); err != nil {
		return err
	}
	for _, id := range o.InstanceIDs {
		if !podNameRegexp.MatchString(id) {
			return errors.Errorf(
				"instanceID must be a valid pod name (lowercase, alphanumeric, hyphens): %s",
				id,
			)
		}
	}
	if o.Level != "" && !slices.Contains(allowedEventLevels, o.Level) {
		return errors.Errorf("level must be one of %v: %s", allowedEventLevels, o.Level)
	}
	return nil
}

// ListEvents 查询应用环境事件，自动翻页拉取全部（受 limit 约束），按创建时间倒序返回。
func ListEvents(
	ctx context.Context,
	cli client.Client,
	appID, envName string,
	opts EventsOptions,
) ([]client.Event, error) {
	var events []client.Event

	for page := 1; ; page++ {
		result, err := cli.ListEvents(ctx, appID, envName, client.ListEventsOptions{
			InstanceIDs: opts.InstanceIDs,
			Level:       opts.Level,
			Page:        page,
			PageSize:    client.DefaultListAppInstancesPageSize,
		})
		if err != nil {
			return nil, err
		}

		slog.Debug(
			"fetched events page",
			"appID", appID,
			"envName", envName,
			"page", page,
			"instanceIDs", opts.InstanceIDs,
			"level", opts.Level,
			"resultsCount", len(result.Events),
			"totalCount", result.Total,
		)

		events = append(events, result.Events...)
		if len(result.Events) == 0 || (result.Total > 0 && int64(len(events)) >= result.Total) {
			break
		}
		if opts.Limit > 0 && len(events) >= opts.Limit {
			break
		}
	}

	if opts.Limit > 0 && len(events) > opts.Limit {
		events = events[:opts.Limit]
	}

	// 按创建时间倒序展示，不依赖 BCS 返回顺序
	slices.SortFunc(events, func(a, b client.Event) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})

	return events, nil
}

// EventOutput 事件表格展示结构（kubectl get events 风格）。
type EventOutput struct {
	// Age 事件发生相对当前的时间
	Age string `json:"age"`
	// Level 事件级别
	Level string `json:"level"`
	// Type 事件类型
	Type string `json:"type"`
	// Component 组件名称
	Component string `json:"component"`
	// Resource 关联的资源（kind/name）
	Resource string `json:"resource"`
	// Message 事件内容
	Message string `json:"message"`
}

// BuildEventOutputs 将事件列表转换为表格展示结构，并计算相对时间。
func BuildEventOutputs(events []client.Event, now time.Time) []EventOutput {
	outputs := make([]EventOutput, 0, len(events))
	for _, e := range events {
		outputs = append(outputs, EventOutput{
			Age:       FormatAge(now.Sub(e.CreatedAt)),
			Level:     e.Level,
			Type:      e.Type,
			Component: e.ComponentName,
			Resource:  fmt.Sprintf("%s/%s", e.ResourceKind, e.ResourcesName),
			Message:   e.Content,
		})
	}
	return outputs
}

// FormatAge 将时间差格式化为 kubectl 风格的相对时间（如 2m34s、1h2m、3d4h）。
func FormatAge(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		m := int(d.Minutes())
		s := int(d.Seconds()) % 60
		if s == 0 {
			return fmt.Sprintf("%dm", m)
		}
		return fmt.Sprintf("%dm%ds", m, s)
	case d < 24*time.Hour:
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%dm", h, m)
	default:
		days := int(d.Hours()) / 24
		h := int(d.Hours()) % 24
		if h == 0 {
			return fmt.Sprintf("%dd", days)
		}
		return fmt.Sprintf("%dd%dh", days, h)
	}
}
