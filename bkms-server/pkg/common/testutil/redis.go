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

package testutil

import (
	"context"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	bkmsredis "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/redis"
)

// RedisFaultHook 通过 go-redis Hook 拦截指定命令，用于在单测中模拟 Redis 故障与慢响应，
// 避免修改全局 bkmsredis.Client() 单例或自行起停进程外依赖。
type RedisFaultHook struct {
	// Cmd 匹配要拦截的 Redis 命令名（大小写不敏感，如 "get"、"set"、"del"）；为空时匹配所有命令。
	Cmd string
	// Err 非 nil 时，在阻塞/延迟结束后直接返回该错误并短路底层执行。
	Err error
	// Delay > 0 时，模拟固定时长的慢响应（等待期间响应 ctx.Done()）。
	Delay time.Duration
	// BlockCh 非 nil 时，阻塞直至该 channel 关闭或 ctx.Done() 触发（便于并发单测精确控制放行时机）。
	BlockCh <-chan struct{}
}

// DialHook 实现 go-redis Hook 接口（透传建连阶段）。
func (h *RedisFaultHook) DialHook(next goredis.DialHook) goredis.DialHook {
	return next
}

// ProcessHook 实现 go-redis Hook 接口，按配置注入阻塞、延迟或错误。
func (h *RedisFaultHook) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		if h.Cmd != "" && !strings.EqualFold(cmd.Name(), h.Cmd) {
			return next(ctx, cmd)
		}
		if h.BlockCh != nil {
			select {
			case <-ctx.Done():
				cmd.SetErr(ctx.Err())
				return ctx.Err()
			case <-h.BlockCh:
			}
		}
		if h.Delay > 0 {
			timer := time.NewTimer(h.Delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				cmd.SetErr(ctx.Err())
				return ctx.Err()
			case <-timer.C:
			}
		}
		if h.Err != nil {
			cmd.SetErr(h.Err)
			return h.Err
		}
		return next(ctx, cmd)
	}
}

// ProcessPipelineHook 实现 go-redis Hook 接口（透传 pipeline 阶段）。
func (h *RedisFaultHook) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return next
}

// NewHookedRedisClient 基于全局测试 Redis 地址创建一个独立 *redis.Client 并挂载指定 hooks，
// 在测试结束时自动关闭连接，不影响全局 bkmsredis.Client()。
// 调用前须先通过 bkmsredis.InitClientForTest() 初始化测试 Redis。
func NewHookedRedisClient(t interface{ Cleanup(func()) }, hooks ...goredis.Hook) *goredis.Client {
	cli := goredis.NewClient(&goredis.Options{
		Addr:                  bkmsredis.Client().Options().Addr,
		ContextTimeoutEnabled: true,
	})
	for _, h := range hooks {
		cli.AddHook(h)
	}
	t.Cleanup(func() {
		_ = cli.Close()
	})
	return cli
}
