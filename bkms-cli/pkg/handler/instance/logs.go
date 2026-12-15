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

// Package instance logs.go 提供应用实例日志查询相关业务逻辑
package instance

import (
	"context"
	"log/slog"
	"os"
	"reflect"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/stringx"
)

const (
	// DefaultTailLines 一次性拉取日志时的默认行数。
	DefaultTailLines int64 = 50
	// DefaultFollowTailLines follow 模式首次拉取的默认行数。
	DefaultFollowTailLines int64 = 50
	// followWindowTailLines follow 模式轮询时每次拉取的行数窗口（内部增量检测用，非对外默认值）。
	// 窗口需覆盖一个轮询周期内的日志增量，取值过小会漏读日志。
	followWindowTailLines int64 = 500
	// followPollInterval follow 模式轮询间隔。
	followPollInterval = 2 * time.Second
)

// LogsOptions 查询应用实例日志命令选项。
type LogsOptions struct {
	AppID      string `validate:"required"`
	EnvName    string `validate:"required"`
	InstanceID string `validate:"required"`
	// TailLines 日志行数（从尾部起算），范围 [1, 2000]；0 表示未指定，使用各模式默认值。
	TailLines int64 `validate:"gte=0"`
	// Previous 是否获取重启前日志。
	Previous bool
	// Follow 是否持续追踪日志。
	Follow bool
	// Download 是否下载完整日志到本地文件。
	Download bool
	// OutputFile 下载文件保存路径，为空时使用服务端返回的文件名。
	OutputFile string
}

// Validate 校验日志查询参数并填充默认值。
func (o *LogsOptions) Validate() error {
	stringx.TrimSpaceRecursive(reflect.ValueOf(o))
	if err := validator.New().Struct(o); err != nil {
		return err
	}
	if !podNameRegexp.MatchString(o.InstanceID) {
		return errors.Errorf(
			"instanceID must be a valid pod name (lowercase, alphanumeric, hyphens): %s",
			o.InstanceID,
		)
	}
	if o.TailLines > 2000 {
		return errors.Errorf("tail lines must be in range [1, 2000]: %d", o.TailLines)
	}
	if o.Follow && o.Previous {
		return errors.New("--previous cannot be used together with --follow")
	}
	if o.Follow && o.Download {
		return errors.New("--follow cannot be used together with --download")
	}
	if o.OutputFile != "" && !o.Download {
		return errors.New("--output-file can only be used together with --download")
	}
	return nil
}

// ListLogs 一次性拉取应用实例日志。
func ListLogs(
	ctx context.Context,
	cli client.Client,
	opts LogsOptions,
) ([]client.LogEntry, error) {
	tailLines := opts.TailLines
	if tailLines == 0 {
		tailLines = DefaultTailLines
	}

	entries, err := cli.ListAppInstanceLogs(
		ctx,
		opts.AppID,
		opts.EnvName,
		opts.InstanceID,
		client.ListAppInstanceLogsOptions{Previous: opts.Previous, TailLines: tailLines},
	)
	if err != nil {
		return nil, errors.Wrap(err, "list app instance logs")
	}

	return entries, nil
}

// FollowLogs 持续追踪应用实例日志，按固定间隔轮询增量并逐行输出，直到上下文取消。
func FollowLogs(ctx context.Context, cli client.Client, opts LogsOptions) error {
	firstTailLines := opts.TailLines
	if firstTailLines == 0 {
		firstTailLines = DefaultFollowTailLines
	}

	entries, err := cli.ListAppInstanceLogs(
		ctx,
		opts.AppID,
		opts.EnvName,
		opts.InstanceID,
		client.ListAppInstanceLogsOptions{Previous: opts.Previous, TailLines: firstTailLines},
	)
	if err != nil {
		// 用户主动取消（如 Ctrl+C）属于正常退出，不报错
		if ctx.Err() != nil {
			return nil
		}
		return errors.Wrap(err, "fetch initial logs")
	}
	PrintLogEntries(entries)
	cursor := newLogCursor(entries)

	ticker := time.NewTicker(followPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}

		entries, err := cli.ListAppInstanceLogs(
			ctx,
			opts.AppID,
			opts.EnvName,
			opts.InstanceID,
			client.ListAppInstanceLogsOptions{Previous: opts.Previous, TailLines: followWindowTailLines},
		)
		if err != nil {
			// 用户取消（如 Ctrl+C）属于正常退出，不报错
			if ctx.Err() != nil {
				return nil
			}
			return errors.Wrap(err, "fetch logs while following")
		}

		PrintLogEntries(cursor.advance(entries))
	}
}

// DownloadLogs 下载应用实例完整日志到本地文件，返回保存路径。
func DownloadLogs(ctx context.Context, cli client.Client, opts LogsOptions) (string, error) {
	result, err := cli.DownloadAppInstanceLogs(
		ctx,
		opts.AppID,
		opts.EnvName,
		opts.InstanceID,
		client.DownloadAppInstanceLogsOptions{Previous: opts.Previous},
	)
	if err != nil {
		return "", errors.Wrap(err, "download app instance logs")
	}

	target := opts.OutputFile
	if target == "" {
		target = result.Filename
	}

	if err := os.WriteFile(target, result.Content, 0o644); err != nil {
		return "", errors.Wrapf(err, "write logs to %s", target)
	}

	return target, nil
}

// PrintLogEntries 逐行输出日志（kubectl logs 风格：timestamp content）。
func PrintLogEntries(entries []client.LogEntry) {
	for _, entry := range entries {
		console.Info("%s %s", entry.Timestamp, entry.Content)
	}
}

// logCursor follow 模式的读取游标，记录已输出的最后一条日志，用于识别轮询窗口中的新增日志。
type logCursor struct {
	// last 已输出的最后一条日志；为 nil 表示还没有输出过日志
	last *client.LogEntry
}

// newLogCursor 基于首次拉取的日志创建游标。
func newLogCursor(entries []client.LogEntry) *logCursor {
	cursor := &logCursor{}
	if len(entries) > 0 {
		cursor.last = &entries[len(entries)-1]
	}
	return cursor
}

// advance 返回窗口中游标之后的新增日志，并将游标推进到新增日志的末尾。
func (c *logCursor) advance(entries []client.LogEntry) []client.LogEntry {
	var fresh []client.LogEntry
	if c.last == nil {
		fresh = entries
	} else {
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].Timestamp == c.last.Timestamp && entries[i].Content == c.last.Content {
				fresh = entries[i+1:]
				break
			}
			if i == 0 {
				// 游标已滚出窗口，无法判断增量，按全部为新日志处理
				slog.Debug(
					"log cursor not found in latest window, logs may have rolled over",
					"cursorTimestamp", c.last.Timestamp,
				)
				fresh = entries
			}
		}
	}
	if len(fresh) > 0 {
		c.last = &fresh[len(fresh)-1]
	}
	return fresh
}
