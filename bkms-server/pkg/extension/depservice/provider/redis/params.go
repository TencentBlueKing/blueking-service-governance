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

package redis

import (
	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/types"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/dbm"
)

var validate = validator.New(validator.WithRequiredStructEnabled())

// compile-time check
var _ types.ProvisionParams = (*CreateParams)(nil)

// CreateParams 创建 Redis 服务实例所需的业务参数。
//
// 集群部署（Twemproxy*/Predixy*）与主从部署（RedisInstance）共用本结构，
// 但 DBM 工单 details 字段不同：主从模式会把 ClusterName/Databases 组装为 Infos。
type CreateParams struct {
	// BkBizID 所属业务的蓝鲸 CMDB 业务 ID
	BkBizID int `mapstructure:"bkBizID" validate:"required"`
	// BkCloudID 管控区域 ID，0 表示直连区域
	BkCloudID int `mapstructure:"bkCloudID"`
	// DBAppAbbr 从蓝鲸 CMDB 获取的 DBM 业务代号，集群和主从工单均必填
	DBAppAbbr string `mapstructure:"dbAppAbbr" validate:"required"`
	// ClusterType 部署架构，决定工单类型
	ClusterType dbm.ClusterType `mapstructure:"clusterType" validate:"required"`
	// ClusterName DBM 集群标识，参与域名生成，创建后不可修改。
	// 集群模式：写入 REDIS_CLUSTER_APPLY.details.cluster_name；
	// 主从模式：写入 REDIS_INS_APPLY.details.infos[].cluster_name，并作为创建后回查依据。
	ClusterName string `mapstructure:"clusterName" validate:"required"`
	// ClusterAlias 集群别名，集群部署时使用 BKMS 实例名称
	ClusterAlias string `mapstructure:"clusterAlias"`
	// DBVersion Redis 数据库版本，如 Redis-6
	DBVersion string `mapstructure:"dbVersion" validate:"required"`
	// RedisPwd Redis 访问密码，集群部署时用作 Proxy 访问密码
	RedisPwd string `mapstructure:"redisPwd" validate:"required"`

	// --- 集群部署专用 ---
	// ProxyPort 集群访问端口
	ProxyPort int `mapstructure:"proxyPort" validate:"required_unless=ClusterType RedisInstance,omitempty,gt=0"`
	// ClusterShardNum 集群总分片数（后端存储组数 × 单机分片数）
	ClusterShardNum int `mapstructure:"clusterShardNum" validate:"required_unless=ClusterType RedisInstance,omitempty,gt=0"`

	// --- 主从部署专用 ---
	// Port 主从部署起始端口
	Port int `mapstructure:"port" validate:"required_if=ClusterType RedisInstance,omitempty,gt=0"`
	// Databases Redis 逻辑数据库数量（REDIS_INS_APPLY.infos[].databases）
	Databases int `mapstructure:"databases" validate:"required_if=ClusterType RedisInstance,omitempty,gt=0"`

	// --- 通用 ---
	// DisasterToleranceLevel 容灾级别
	DisasterToleranceLevel string `mapstructure:"disasterToleranceLevel"`
	// ResourceSpec 资源池申请的资源规格、数量和地域约束
	ResourceSpec *dbm.ResourceSpec `mapstructure:"resourceSpec"`
}

// Validate 校验创建参数（含按部署模式的必填字段）
func (p *CreateParams) Validate() error {
	if err := validate.Struct(p); err != nil {
		return err
	}
	if p.ClusterType != dbm.ClusterTypeRedisInstance && !dbm.IsProxyClusterType(p.ClusterType) {
		return errors.Errorf("unsupported clusterType: %s", p.ClusterType)
	}
	return nil
}

// ToTicketType 根据集群类型推断创建工单类型。
// 调用方应先 Validate；未知类型默认按集群工单处理。
func (p *CreateParams) ToTicketType() dbm.TicketType {
	switch p.ClusterType {
	case dbm.ClusterTypeRedisInstance:
		return dbm.TicketTypeRedisInsApply
	default:
		return dbm.TicketTypeRedisClusterApply
	}
}

// ToCreateRedisParams 组装 DBM CreateRedis 参数。
// 主从模式下将 ClusterName/Databases 映射为 Infos，供 REDIS_INS_APPLY 消费。
// 调用方应先 Validate，本方法按已通过校验的部署模式填充字段。
func (p *CreateParams) ToCreateRedisParams() *dbm.CreateRedisParams {
	params := &dbm.CreateRedisParams{
		BkBizID:     p.BkBizID,
		TicketType:  p.ToTicketType(),
		BkCloudID:   p.BkCloudID,
		DBAppAbbr:   p.DBAppAbbr,
		ClusterType: p.ClusterType,
		DBVersion:   p.DBVersion,
		// 和 DBM 保持一致，只允许从资源池上申请
		IPSource:               dbm.IPSourceResourcePool,
		ResourceSpec:           p.ResourceSpec,
		DisasterToleranceLevel: p.DisasterToleranceLevel,
	}
	switch {
	case p.ClusterType == dbm.ClusterTypeRedisInstance:
		params.Port = p.Port
		params.RedisPwd = p.RedisPwd
		params.Infos = []dbm.RedisInsInfo{{
			ClusterName: p.ClusterName,
			Databases:   p.Databases,
		}}
	case dbm.IsProxyClusterType(p.ClusterType):
		params.ClusterName = p.ClusterName
		params.ClusterAlias = p.ClusterAlias
		params.ProxyPort = p.ProxyPort
		params.ProxyPwd = p.RedisPwd
		params.ClusterShardNum = p.ClusterShardNum
	}
	return params
}
