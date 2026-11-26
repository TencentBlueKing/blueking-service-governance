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

// Package polaris 提供北极星 SDK 的统一抽象接口与开源实现。
//
// 本包导出 Consumer（按接入点多实例，由 NewConsumer 创建）接口和 Instance 数据类型，
// 并提供基于开源北极星 SDK (github.com/polarismesh/polaris-go) 的默认实现。
//
// 内部私有版本通过 go.work replace 替换本 module 为私有 SDK 实现，
// 对外接口保持一致，调用方无需改动。
package polaris

import (
	"context"
	"log/slog"

	"github.com/pkg/errors"
	polarissdk "github.com/polarismesh/polaris-go"
	polarisapi "github.com/polarismesh/polaris-go/api"
	polarismodel "github.com/polarismesh/polaris-go/pkg/model"
)

// Instance 北极星实例信息
type Instance struct {
	// IP 实例 IP（对应 Pod IP）
	IP string
	// Port 实例端口（对应应用监听的服务端口）
	Port uint32
	// Weight 实际生效权重
	Weight int
	// StaticWeight 注册时的静态权重
	StaticWeight int
	// IsHealthy 健康状态
	IsHealthy bool
	// IsIsolated 隔离状态
	IsIsolated bool
	// EnableHealthCheck 是否启用健康检查
	EnableHealthCheck bool
	// Metadata 元数据
	Metadata map[string]string
}

// Consumer 一个北极星接入点的消费端。不同接入点各自创建 Consumer，进程内可同时存在多个。
//
// 实现必须是协程安全的；Close 之后不能再调用 GetInstances
type Consumer interface {
	// GetInstances 查询指定服务下的所有实例，返回已归一化的 Instance 列表。
	GetInstances(ctx context.Context, namespace, serviceName string) ([]*Instance, error)
	// Close 释放底层 SDK 资源。
	Close() error
}

// NewConsumer 为一个北极星接入点创建消费端。
//
// joinPoint 为北极星接入点名称，仅私有 SDK 支持；addresses 为 SDK 直连地址（host:port）。
// 开源实现不支持 joinPoint，会忽略它并告警，只使用 addresses，因此调用方需保证 addresses 非空。
//
// 进程内会同时存在多个 SDK 上下文，因此关闭了两项进程级共享资源：
// 统计上报（默认每个上下文都监听 28080 端口）与本地缓存持久化（默认共用 ./polaris/backup 目录，
// 不同接入点上的同名服务会互相覆盖）
func NewConsumer(ctx context.Context, joinPoint string, addresses []string) (Consumer, error) {
	if len(addresses) == 0 {
		return nil, errors.New("polaris sdk addresses are required by the open-source sdk")
	}
	if joinPoint != "" {
		slog.WarnContext(ctx, "polaris joinPoint is not supported by the open-source sdk, ignored",
			slog.String("join_point", joinPoint))
	}

	apiCfg := polarisapi.NewConfiguration()
	apiCfg.GetGlobal().GetServerConnector().SetAddresses(addresses)
	apiCfg.GetGlobal().GetStatReporter().SetEnable(false)
	apiCfg.GetConsumer().GetLocalCache().SetPersistEnable(false)

	consumer, err := polarissdk.NewConsumerAPIByConfig(apiCfg)
	if err != nil {
		return nil, errors.Wrapf(err, "create polaris consumer api for %v", addresses)
	}
	return &defaultConsumer{consumer: consumer}, nil
}

// defaultConsumer 基于开源北极星 SDK 的 Consumer 实现
type defaultConsumer struct {
	consumer polarissdk.ConsumerAPI
}

// GetInstances 查询指定服务下的所有实例并归一化为 Instance。
func (c *defaultConsumer) GetInstances(_ context.Context, namespace, serviceName string) ([]*Instance, error) {
	req := &polarissdk.GetAllInstancesRequest{}
	req.Namespace = namespace
	req.Service = serviceName

	resp, err := c.consumer.GetAllInstances(req)
	if err != nil {
		return nil, errors.Wrapf(err, "get instances for polaris service %s/%s", namespace, serviceName)
	}
	return toInstances(resp), nil
}

// Close 销毁底层 ConsumerAPI。
func (c *defaultConsumer) Close() error {
	c.consumer.Destroy()
	return nil
}

// toInstances 把 SDK 返回的实例归一化为 Instance
func toInstances(resp *polarismodel.InstancesResponse) []*Instance {
	instances := make([]*Instance, 0, len(resp.Instances))
	for _, item := range resp.Instances {
		instances = append(instances, &Instance{
			IP:                item.GetHost(),
			Port:              item.GetPort(),
			Weight:            item.GetWeight(),
			StaticWeight:      0,
			IsHealthy:         item.IsHealthy(),
			IsIsolated:        item.IsIsolated(),
			EnableHealthCheck: item.IsEnableHealthCheck(),
			Metadata:          item.GetMetadata(),
		})
	}
	return instances
}
