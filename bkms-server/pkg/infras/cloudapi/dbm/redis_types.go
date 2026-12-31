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

package dbm

import (
	"strconv"
	"strings"
)

// ClusterType DBM Redis 集群类型（cluster_type 枚举）
type ClusterType string

const (
	// Redis 集群部署
	// ClusterTypeTwemproxyRedis 对应 TendisCache
	ClusterTypeTwemproxyRedis ClusterType = "TwemproxyRedisInstance"
	// ClusterTypeTwemproxyTendisSSD 对应 TendisSSD
	ClusterTypeTwemproxyTendisSSD ClusterType = "TwemproxyTendisSSDInstance"
	// ClusterTypePredixyRedisCluster 对应 RedisCluster
	ClusterTypePredixyRedisCluster ClusterType = "PredixyRedisCluster"
	// ClusterTypePredixyTendisplus 对应 TendisPlus 集群版
	ClusterTypePredixyTendisplus ClusterType = "PredixyTendisplusCluster"

	// Redis 主从部署
	// ClusterTypeRedisInstance 对应页面 "主从部署"
	ClusterTypeRedisInstance ClusterType = "RedisInstance"
)

// IsProxyClusterType 判断是否为含 Proxy 的集群类型（区别于主从实例 RedisInstance）
func IsProxyClusterType(clusterType ClusterType) bool {
	switch clusterType {
	case ClusterTypeTwemproxyRedis, ClusterTypeTwemproxyTendisSSD,
		ClusterTypePredixyRedisCluster, ClusterTypePredixyTendisplus:
		return true
	default:
		return false
	}
}

// ClusterInfo 集群信息
type ClusterInfo struct {
	ID           int         `json:"id"`
	MajorVersion string      `json:"major_version"`
	Region       string      `json:"region"`
	Domain       string      `json:"domain"`
	Port         int         `json:"port"`
	Status       string      `json:"status"`
	ClusterType  ClusterType `json:"cluster_type"`
	BkBizID      int         `json:"bk_biz_id"`
}

// DisableTicketType 根据集群类型返回对应的禁用工单类型
func DisableTicketType(clusterType ClusterType) TicketType {
	if clusterType == ClusterTypeRedisInstance {
		return TicketTypeRedisClose
	}
	return TicketTypeRedisProxyClose
}

// DeleteTicketType 根据集群类型返回对应的删除工单类型
func DeleteTicketType(clusterType ClusterType) TicketType {
	if clusterType == ClusterTypeRedisInstance {
		return TicketTypeRedisInstanceDestroy
	}
	return TicketTypeRedisDestroy
}

// ------------------------------------------ Redis 工单参数 ------------------------------------------

// CreateRedisParams DBM 创建 Redis 工单参数（聚合 cluster 与 master_slave 两种部署模式所需字段）
type CreateRedisParams struct {
	// 所属业务的蓝鲸 CMDB 业务 ID
	BkBizID int `json:"bk_biz_id"`
	// 单据类型（REDIS_CLUSTER_APPLY / REDIS_INS_APPLY）
	TicketType TicketType `json:"ticket_type"`
	// 管控区域 ID，0 表示直连区域
	BkCloudID int `json:"bk_cloud_id"`
	// DBM 业务代号，参与集群域名生成
	DBAppAbbr string `json:"db_app_abbr"`
	// 部署架构，见 ClusterType* 常量
	ClusterType ClusterType `json:"cluster_type"`

	// --- 通用字段 ---
	// Redis 数据库版本，如 Redis-6
	DBVersion string `json:"db_version"`
	// 部署地域（城市），如深圳
	CityCode string `json:"city_code,omitempty"`
	// 容灾级别，见 DisasterTolerance* 常量，NONE 表示无容灾要求
	DisasterToleranceLevel string `json:"disaster_tolerance_level,omitempty"`
	// 主机资源来源，resource_pool 表示从资源池申请
	IPSource string `json:"ip_source"`
	// 资源池申请规格（ip_source = resource_pool 时必填）
	ResourceSpec *ResourceSpec `json:"resource_spec"`

	// --- 集群部署（REDIS_CLUSTER_APPLY）专用字段 ---
	// 集群标识，参与域名生成，仅含小写字母、数字和连字符，创建后不可修改
	ClusterName string `json:"cluster_name"`
	// 集群展示别名，DBM 支持创建后修改
	ClusterAlias string `json:"cluster_alias"`
	// 集群访问端口
	ProxyPort int `json:"proxy_port"`
	// 集群访问密码，不传时由 DBM 随机生成
	ProxyPwd string `json:"proxy_pwd,omitempty"`
	// 集群总分片数（后端存储组数 × 单机分片数），PredixyRedisCluster 和 PredixyTendisplusCluster 要求至少 3 个
	ClusterShardNum int `json:"cluster_shard_num"`

	// --- 主从部署（REDIS_INS_APPLY）专用字段 ---
	// 主从部署起始端口
	Port int `json:"port"`
	// 主从部署访问密码，不传时由 DBM 随机生成
	RedisPwd string `json:"redis_pwd"`
	// 是否为追加部署（false 新建，true 追加到已有机器）
	AppendApply bool `json:"append_apply"`
	// 主从集群信息列表，每个元素代表一个主从集群
	Infos []RedisInsInfo `json:"infos,omitempty"`

	// --- 其他 ---
	// 单据备注, 可选
	Remark string `json:"remark,omitempty"`
	// 是否忽略重复单据校验，默认 false
	IgnoreDuplication bool `json:"ignore_duplication,omitempty"`
	// 幂等键，当前未传给 DBM 创建工单接口
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

// DisableRedisParams DBM 禁用 Redis 工单参数
type DisableRedisParams struct {
	// 业务 ID
	BkBizID int `json:"bk_biz_id"`
	// 单据类型（REDIS_CLOSE / REDIS_PROXY_CLOSE，可通过 DisableTicketType(clusterType) 获取）
	TicketType TicketType `json:"ticket_type"`
	// 待禁用的集群 ID
	ClusterID int `json:"cluster_id"`
	// 是否强制禁用，默认 false
	Force bool `json:"force"`
}

// DeleteRedisParams DBM 删除 Redis 工单参数
//   - REDIS_DESTROY（集群删除）：单集群操作，使用 ClusterID
//   - REDIS_INSTANCE_DESTROY（主从删除）：多集群操作，使用 ClusterIDs
type DeleteRedisParams struct {
	// 业务 ID
	BkBizID int `json:"bk_biz_id"`
	// 单据类型（REDIS_DESTROY / REDIS_INSTANCE_DESTROY，可通过 DeleteTicketType(clusterType) 获取）
	TicketType TicketType `json:"ticket_type"`
	// 集群 ID（REDIS_DESTROY 使用）
	ClusterID int `json:"cluster_id,omitempty"`
	// 集群 ID 列表（REDIS_INSTANCE_DESTROY 使用）
	ClusterIDs []int `json:"cluster_ids,omitempty"`
	// 是否强制删除，默认 false
	Force bool `json:"force"`
}

// ------------------------------------------ Redis 工单内部类型 ------------------------------------------

// createTicketPayload 创建 Redis 工单顶层请求体
type createTicketPayload struct {
	BkBizID           int        `json:"bk_biz_id"`
	TicketType        TicketType `json:"ticket_type"`
	Details           any        `json:"details"`
	Remark            string     `json:"remark,omitempty"`
	IgnoreDuplication bool       `json:"ignore_duplication"`
}

// redisClusterApplyDetails REDIS_CLUSTER_APPLY（Redis 集群部署）单据 details
type redisClusterApplyDetails struct {
	BkCloudID              int           `json:"bk_cloud_id"`
	DBAppAbbr              string        `json:"db_app_abbr"`
	ClusterName            string        `json:"cluster_name"`
	ClusterAlias           string        `json:"cluster_alias,omitempty"`
	ClusterType            ClusterType   `json:"cluster_type"`
	DBVersion              string        `json:"db_version"`
	ProxyPort              int           `json:"proxy_port"`
	ProxyPwd               string        `json:"proxy_pwd,omitempty"`
	CityCode               string        `json:"city_code"`
	DisasterToleranceLevel string        `json:"disaster_tolerance_level"`
	ClusterShardNum        int           `json:"cluster_shard_num"`
	IPSource               string        `json:"ip_source"`
	ResourceSpec           *ResourceSpec `json:"resource_spec"`
}

// redisInsApplyDetails REDIS_INS_APPLY（Redis 主从节点部署）单据 details
type redisInsApplyDetails struct {
	BkCloudID              int            `json:"bk_cloud_id"`
	DBAppAbbr              string         `json:"db_app_abbr"`
	ClusterType            ClusterType    `json:"cluster_type"`
	DBVersion              string         `json:"db_version,omitempty"`
	Port                   int            `json:"port,omitempty"`
	RedisPwd               string         `json:"redis_pwd,omitempty"`
	CityCode               string         `json:"city_code"`
	DisasterToleranceLevel string         `json:"disaster_tolerance_level"`
	AppendApply            bool           `json:"append_apply"`
	IPSource               string         `json:"ip_source"`
	Infos                  []RedisInsInfo `json:"infos"`
	ResourceSpec           *ResourceSpec  `json:"resource_spec"`
}

// disableTicketPayload 禁用 Redis 工单顶层请求体
type disableTicketPayload struct {
	BkBizID    int                 `json:"bk_biz_id"`
	TicketType TicketType          `json:"ticket_type"`
	Details    disableRedisDetails `json:"details"`
}

// disableRedisDetails REDIS_CLOSE / REDIS_PROXY_CLOSE 单据 details
type disableRedisDetails struct {
	ClusterID int  `json:"cluster_id"`
	Force     bool `json:"force"`
}

// deleteTicketPayload 删除 Redis 工单顶层请求体
type deleteTicketPayload struct {
	BkBizID    int        `json:"bk_biz_id"`
	TicketType TicketType `json:"ticket_type"`
	Details    any        `json:"details"`
}

// deleteRedisClusterDetails REDIS_DESTROY 单据 details（单集群操作）
type deleteRedisClusterDetails struct {
	ClusterID int  `json:"cluster_id"`
	Force     bool `json:"force"`
}

// deleteRedisInstanceDetails REDIS_INSTANCE_DESTROY 单据 details（多集群操作）
type deleteRedisInstanceDetails struct {
	ClusterIDs []int `json:"cluster_ids"`
	Force      bool  `json:"force"`
}

// filterClustersOpts DBM 过滤集群接口（/dbbase/filter_clusters/）的查询参数。
// 仅设置非空字段会被下发，空字段交由 DBM 使用默认值。
type filterClustersOpts struct {
	// BkBizID 业务 ID，0 表示不限制
	BkBizID int
	// ClusterIDs 集群 ID 列表，多个以逗号分隔（如 "1,2,3"）
	ClusterIDs []int
	// ClusterType 集群类型，多个以逗号分隔（如 "tendbha,tendbsingle"）
	ClusterType string
	// DBType DB 类型（如 mysql、redis、mongodb）
	DBType string
	// Name 集群标识或别名模糊查询
	Name string
	// ExactDomain 域名精确查询
	ExactDomain string
	// Limit 分页限制，0 表示不下发（DBM 默认 -1 不分页返回全部）
	Limit int
	// Offset 分页起始
	Offset int
}

// toQueryParams 将查询结构体转换为下发给 DBM 的 query 参数，空字段不下发。
func (q *filterClustersOpts) toQueryParams() map[string]string {
	params := make(map[string]string)
	if q == nil {
		return params
	}
	if q.BkBizID != 0 {
		params["bk_biz_id"] = strconv.Itoa(q.BkBizID)
	}
	if len(q.ClusterIDs) > 0 {
		clusterIDs := make([]string, len(q.ClusterIDs))
		for i, id := range q.ClusterIDs {
			clusterIDs[i] = strconv.Itoa(id)
		}
		params["cluster_ids"] = strings.Join(clusterIDs, ",")
	}
	if q.ClusterType != "" {
		params["cluster_type"] = q.ClusterType
	}
	if q.DBType != "" {
		params["db_type"] = q.DBType
	}
	if q.Name != "" {
		params["name"] = q.Name
	}
	if q.ExactDomain != "" {
		params["exact_domain"] = q.ExactDomain
	}
	if q.Limit != 0 {
		params["limit"] = strconv.Itoa(q.Limit)
	}
	if q.Offset != 0 {
		params["offset"] = strconv.Itoa(q.Offset)
	}
	return params
}

// filterClusterItem DBM 过滤集群接口返回的集群项
type filterClusterItem struct {
	ID                int         `json:"id"`
	Status            string      `json:"status"`
	ClusterName       string      `json:"cluster_name"`
	MajorVersion      string      `json:"major_version"`
	Region            string      `json:"region"`
	ClusterAccessPort int         `json:"cluster_access_port"`
	MasterDomain      string      `json:"master_domain"`
	BkBizID           int         `json:"bk_biz_id"`
	ClusterType       ClusterType `json:"cluster_type"`
}

// toClusterInfo 将 DBM 集群项转换为对外暴露的 ClusterInfo
func toClusterInfo(item filterClusterItem) *ClusterInfo {
	return &ClusterInfo{
		ID:           item.ID,
		MajorVersion: item.MajorVersion,
		Region:       item.Region,
		Domain:       item.MasterDomain,
		Port:         item.ClusterAccessPort,
		Status:       item.Status,
		ClusterType:  item.ClusterType,
		BkBizID:      item.BkBizID,
	}
}

// ------------------------------------------ Redis 资源规格 ------------------------------------------

// LocationSpec 地域约束
type LocationSpec struct {
	// 部署地域（城市），如深圳
	City string `json:"city,omitempty"`
	// 园区 ID 列表，随机分配时留空
	SubZoneIDs []int `json:"sub_zone_ids,omitempty"`
}

// ResourceSpecItem 单角色资源规格
type ResourceSpecItem struct {
	// DBM 资源规格 ID
	SpecID int `json:"spec_id"`
	// 申请数量，Proxy 按台计算，后端存储按主从组计算（每组一主一从）
	Count int `json:"count"`
	// 地域约束，可选
	LocationSpec *LocationSpec `json:"location_spec,omitempty"`
}

// ResourceSpec 资源池申请规格（ip_source = resource_pool 时必填）
type ResourceSpec struct {
	// Proxy 节点规格（仅集群部署需要）
	Proxy *ResourceSpecItem `json:"proxy,omitempty"`
	// 后端主从节点组规格
	BackendGroup *ResourceSpecItem `json:"backend_group"`
}

// RedisInsInfo master_slave 模式的实例信息（REDIS_INS_APPLY 的 infos 元素）
type RedisInsInfo struct {
	// 主从集群标识，参与域名生成
	ClusterName string `json:"cluster_name"`
	// Redis 逻辑数据库数量
	Databases int `json:"databases"`
}

// 容灾级别（disaster_tolerance_level）枚举值
const (
	// DisasterToleranceNone 无容灾要求
	DisasterToleranceNone = "NONE"
	// DisasterToleranceSameSubzoneCross 指定园区
	DisasterToleranceSameSubzoneCross = "SAME_SUBZONE_CROSS_SWTICH"
	// DisasterToleranceSameSubzone 指定园区（无机架要求）
	DisasterToleranceSameSubzone = "SAME_SUBZONE"
	// DisasterToleranceCrossSubzone 跨园区
	DisasterToleranceCrossSubzone = "CROS_SUBZONE"
	// DisasterToleranceCrossRack 跨机架，不限园区
	DisasterToleranceCrossRack = "CROSS_RACK"
	// DisasterToleranceMaxEachZoneEqual 每个 subzone 尽量均匀分布
	DisasterToleranceMaxEachZoneEqual = "MAX_EACH_ZONE_EQUAL"
)

// 主机来源（ip_source）枚举值
const (
	// IPSourceResourcePool 资源池
	IPSourceResourcePool = "resource_pool"
)
