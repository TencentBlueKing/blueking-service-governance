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

// Package polaris 提供北极星 SDK 的封装，用于查询北极星服务实例状态。
//
// 本包作为 facade 层，对外暴露与具体 SDK 无关的接口和数据类型。
// 具体实现由 libs/bkms-adapter/polaris 包提供，可通过 module replace
// 在编译期切换为不同的 SDK 实现。
//
// 不同接入点的实例查询使用各自的消费端，消费端按接入点懒加载并缓存在进程内，见 consumerPool
package polaris

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"

	polarisadapter "github.com/TencentBlueKing/blueking-service-governance/libs/bkms-adapter/polaris"
	"github.com/pkg/errors"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
)

// Instance 北极星实例信息（类型别名，保持调用方兼容）。
type Instance = polarisadapter.Instance

// Endpoint 一个北极星接入点的 SDK 接入信息，实例查询按它选择消费端
type Endpoint struct {
	// Name 接入点名称，只用于错误信息，不影响消费端的复用
	Name string
	// JoinPoint SDK 接入点名称，仅私有 SDK 支持
	JoinPoint string
	// Addresses SDK 直连地址（host:port）
	Addresses []string
}

// cacheKey 消费端的缓存键：接入信息相同的接入点共用一个消费端，地址顺序不影响结果
func (e Endpoint) cacheKey() string {
	addresses := slices.Sorted(slices.Values(e.Addresses))
	sum := sha256.Sum256([]byte(e.JoinPoint + "\n" + strings.Join(addresses, ",")))
	return hex.EncodeToString(sum[:])
}

var (
	defaultPool   = newConsumerPool(polarisadapter.NewConsumer)
	evictLoopOnce sync.Once
)

// MustWarmUp 启动时创建接入点的消费端，失败直接终止进程
func MustWarmUp(ctx context.Context, endpoint Endpoint) {
	if _, err := consumerOf(ctx, endpoint); err != nil {
		log.Fatalf("failed to init polaris client of access point %s: %v", endpoint.Name, err)
	}
}

// GetInstances 查询接入点上北极星服务的所有实例。
//
// 注意：SDK 内部有最多 15 秒的缓存延迟，可能出现实际存在的服务/实例查询不到等情况。
func GetInstances(ctx context.Context, endpoint Endpoint, namespace, serviceName string) ([]*Instance, error) {
	if namespace == "" || serviceName == "" {
		return nil, errors.New("namespace and serviceName must not be empty")
	}
	consumer, err := consumerOf(ctx, endpoint)
	if err != nil {
		return nil, errors.Wrapf(err, "get polaris consumer of access point %s", endpoint.Name)
	}
	instances, err := consumer.GetInstances(ctx, namespace, serviceName)
	if err != nil {
		return nil, errors.Wrapf(err, "query polaris access point %s", endpoint.Name)
	}
	return instances, nil
}

// consumerOf 从进程级的消费端池中取接入点的消费端，首次使用时启动空闲消费端的定时清理
func consumerOf(ctx context.Context, endpoint Endpoint) (polarisadapter.Consumer, error) {
	evictLoopOnce.Do(func() { go defaultPool.evictLoop(consumerEvictInterval) })
	return defaultPool.get(ctx, endpoint)
}
