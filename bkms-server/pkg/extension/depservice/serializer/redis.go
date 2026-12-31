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

// Package serializer defines Gin input and output serializers for dependency service APIs.
package serializer

import (
	"regexp"
	"time"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/spf13/cast"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/redis"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/dbm"
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/validators" // register global validators
)

func init() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		if err := v.RegisterValidation("redis_instance_name", validateRedisInstanceName); err != nil {
			panic("failed to register redis_instance_name validator: " + err.Error())
		}
		if err := v.RegisterValidation("redis_cluster_name", validateRedisClusterName); err != nil {
			panic("failed to register redis_cluster_name validator: " + err.Error())
		}
	}
}

var redisInstanceNameRegexp = regexp.MustCompile(`^[\p{Han}a-zA-Z0-9_.-]+$`)

func validateRedisInstanceName(fl validator.FieldLevel) bool {
	return redisInstanceNameRegexp.MatchString(fl.Field().String())
}

// redisClusterNameRegexp: 小写字母开头，仅小写字母/数字/连字符
var redisClusterNameRegexp = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func validateRedisClusterName(fl validator.FieldLevel) bool {
	return redisClusterNameRegexp.MatchString(fl.Field().String())
}

// -----------------------------------------------------------------------------
// Path / query inputs
// -----------------------------------------------------------------------------

// WorkspaceURIInput is the path input for workspace-scoped APIs.
type WorkspaceURIInput struct {
	// 工作空间 ID
	WorkspaceID string `uri:"workspaceID" binding:"required,uri_slug"`
}

// WorkspaceInstanceURIInput is the path input for instance-scoped APIs.
type WorkspaceInstanceURIInput struct {
	// 工作空间 ID
	WorkspaceID string `uri:"workspaceID" binding:"required,uri_slug"`
	// Redis 实例 ID
	InstanceID string `uri:"instanceID" binding:"required"`
}

// ListRedisInstancesQueryInput is the query input for listing Redis instances.
type ListRedisInstancesQueryInput struct {
	// 实例状态过滤
	Status string `form:"status"`
	// 作用域类型过滤: workspace / envType / env
	ScopeType string `form:"scopeType"`
}

// -----------------------------------------------------------------------------
// Create
// -----------------------------------------------------------------------------

// CreateRedisInstanceInput is the JSON body for creating a Redis instance.
type CreateRedisInstanceInput struct {
	// BKMS 实例名称，在工作空间内的 Redis 实例中唯一。集群部署时用作 DBM 集群别名。
	// 仅允许汉字、英文字母、数字、连字符、下划线和点号，最多 100 个字符。
	Name string `json:"name" binding:"required,max=100,redis_instance_name"`
	// 作用域类型: workspace / envType / env
	ScopeType string `json:"scopeType" binding:"required,oneof=workspace envType env"`
	// 环境名（env）或环境类型（envType）列表，至少一项。workspace 时留空
	ScopeValues []string `json:"scopeValues"`
	// 描述
	Description string `json:"description"`

	// 管控区域 ID，不填默认为 0, 表示直连区域
	BkCloudID int `json:"bkCloudID"`
	// 部署架构，决定部署模式及工单类型。
	// 集群部署支持 TwemproxyRedisInstance、TwemproxyTendisSSDInstance、PredixyRedisCluster、PredixyTendisplusCluster。
	// 主从部署支持 RedisInstance。
	ClusterType string `json:"clusterType" binding:"required"`
	// DBM 集群标识，参与域名生成，创建后不可修改。以小写字母开头，仅含小写字母、数字和连字符，DBM 页面上限 63 个字符。
	ClusterName string `json:"clusterName" binding:"required,redis_cluster_name"`
	// 版本号（如 Redis-6）
	DBVersion string `json:"dbVersion" binding:"required"`
	// Redis 访问密码，集群部署时用作 Proxy 访问密码
	RedisPwd string `json:"redisPwd" binding:"required"`

	// 集群接入层端口，仅集群部署必填
	ProxyPort int `json:"proxyPort" binding:"required_unless=ClusterType RedisInstance,omitempty,gt=0"`
	// 集群总分片数（后端存储组数 × 单机分片数），仅集群部署必填。
	// DBM 要求 PredixyRedisCluster 和 PredixyTendisplusCluster 至少有 3 个分片。
	ClusterShardNum int `json:"clusterShardNum" binding:"required_unless=ClusterType RedisInstance,omitempty,gt=0"`

	// 主从部署起始端口，仅主从部署必填
	Port int `json:"port" binding:"required_if=ClusterType RedisInstance,omitempty,gt=0"`
	// Redis 逻辑数据库数量，仅主从部署必填
	Databases int `json:"databases" binding:"required_if=ClusterType RedisInstance,omitempty,gt=0"`

	// Redis 容灾级别。CROS_SUBZONE 表示跨园区，SAME_SUBZONE_CROSS_SWTICH 表示指定园区，
	// CROSS_RACK 表示跨机架，NONE 表示无容灾要求（仅在 DBM 环境允许时展示）。
	DisasterToleranceLevel string `json:"disasterToleranceLevel" enums:"CROS_SUBZONE,SAME_SUBZONE_CROSS_SWTICH,CROSS_RACK,NONE"`
	// 资源池申请的资源规格、数量和地域约束
	ResourceSpec *ResourceSpecInput `json:"resourceSpec"`
}

// ResourceSpecInput 资源池申请规格
type ResourceSpecInput struct {
	// Proxy 接入层资源，仅集群部署使用
	Proxy *ResourceSpecItemInput `json:"proxy"`
	// 后端存储主从节点组资源
	BackendGroup *ResourceSpecItemInput `json:"backendGroup"`
}

// ResourceSpecItemInput 单角色资源规格
type ResourceSpecItemInput struct {
	// DBM 资源规格 ID
	SpecID int `json:"specID"`
	// 申请数量，Proxy 按台计算，后端存储按主从组计算
	Count int `json:"count"`
	// 资源部署地域及园区约束
	LocationSpec *LocationSpecInput `json:"locationSpec"`
}

// LocationSpecInput 地域约束
type LocationSpecInput struct {
	// 部署地域（城市），如深圳
	City string `json:"city"`
	// 园区 ID 列表，随机分配时留空
	SubZoneIDs []int `json:"subZoneIDs"`
}

// ToCreateParams 使用工作空间绑定的业务 ID 和 CMDB 中的 DBM 业务代号组装 Redis 创建参数。
func (in *CreateRedisInstanceInput) ToCreateParams(bkBizID int, dbAppAbbr string) *redis.CreateParams {
	params := &redis.CreateParams{
		BkBizID:                bkBizID,
		BkCloudID:              in.BkCloudID,
		DBAppAbbr:              dbAppAbbr,
		ClusterType:            dbm.ClusterType(in.ClusterType),
		ClusterName:            in.ClusterName,
		ClusterAlias:           in.Name,
		DBVersion:              in.DBVersion,
		RedisPwd:               in.RedisPwd,
		ProxyPort:              in.ProxyPort,
		ClusterShardNum:        in.ClusterShardNum,
		Port:                   in.Port,
		Databases:              in.Databases,
		DisasterToleranceLevel: in.DisasterToleranceLevel,
	}
	if in.ResourceSpec != nil {
		params.ResourceSpec = in.ResourceSpec.toDBM()
	}
	return params
}

func (in *ResourceSpecInput) toDBM() *dbm.ResourceSpec {
	if in == nil {
		return nil
	}
	spec := &dbm.ResourceSpec{}
	if in.Proxy != nil {
		spec.Proxy = in.Proxy.toDBM()
	}
	if in.BackendGroup != nil {
		spec.BackendGroup = in.BackendGroup.toDBM()
	}
	return spec
}

func (in *ResourceSpecItemInput) toDBM() *dbm.ResourceSpecItem {
	if in == nil {
		return nil
	}
	item := &dbm.ResourceSpecItem{
		SpecID: in.SpecID,
		Count:  in.Count,
	}
	if in.LocationSpec != nil {
		item.LocationSpec = &dbm.LocationSpec{
			City:       in.LocationSpec.City,
			SubZoneIDs: in.LocationSpec.SubZoneIDs,
		}
	}
	return item
}

// -----------------------------------------------------------------------------
// Outputs
// -----------------------------------------------------------------------------

// EmptyOutput is the JSON response for APIs that return no data.
type EmptyOutput struct{}

// CreateRedisInstanceOutput is the JSON response for creating a Redis instance.
type CreateRedisInstanceOutput struct {
	Data CreateRedisInstanceOutputObj `json:"data"`
}

// CreateRedisInstanceOutputObj contains the created instance id and status.
type CreateRedisInstanceOutputObj struct {
	// 实例 ID
	ID string `json:"id"`
	// 实例状态
	Status string `json:"status"`
}

// ListRedisInstancesOutput is the JSON response for listing Redis instances.
type ListRedisInstancesOutput struct {
	// 实例列表
	Data []*RedisInstanceOutputObj `json:"data"`
}

// GetRedisInstanceOutput is the JSON response for getting a Redis instance.
type GetRedisInstanceOutput struct {
	Data *RedisInstanceOutputObj `json:"data"`
}

// RedisInstanceOutputObj is the JSON representation of a Redis service instance.
// Credentials are never included.
type RedisInstanceOutputObj struct {
	// 实例 ID
	ID string `json:"id"`
	// BKMS 实例名称，集群部署时用作 DBM 集群别名
	Name string `json:"name"`
	// 服务名
	ServiceName string `json:"serviceName"`
	// Provider 类型
	ProviderType string `json:"providerType"`
	// 作用域类型
	ScopeType string `json:"scopeType"`
	// 作用域内的全部环境名或环境类型，workspace 时为空数组
	ScopeValues []string `json:"scopeValues"`
	// 工作空间 ID
	WorkspaceID string `json:"workspaceID"`
	// 引用该实例的应用 ID 列表（由绑定反查）
	UsedAppIDs []string `json:"usedAppIDs"`
	// 非敏感配置
	Config RedisInstanceConfigOutput `json:"config"`
	// 实例状态
	Status string `json:"status"`
	// 状态详情
	Message string `json:"message"`
	// 操作人
	Operator string `json:"operator"`
	// 描述
	Description string `json:"description"`
	// 创建时间
	CreatedAt string `json:"createdAt"`
	// 更新时间
	UpdatedAt string `json:"updatedAt"`
}

// RedisInstanceConfigOutput exposes non-sensitive Redis config fields.
type RedisInstanceConfigOutput struct {
	// DBM 集群 ID
	ClusterID int `json:"clusterID,omitempty"`
	// DBM 集群标识
	ClusterName string `json:"clusterName,omitempty"`
	// 部署架构
	ClusterType string `json:"clusterType,omitempty"`
	// Redis 数据库版本，如 Redis-6
	DBVersion string `json:"dbVersion,omitempty"`
	// DBM 返回的部署地域
	Region string `json:"region,omitempty"`
	// 访问域名
	Domain string `json:"domain,omitempty"`
	// 访问端口
	Port int `json:"port,omitempty"`
	// 所属业务的蓝鲸 CMDB 业务 ID
	BkBizID int `json:"bkBizID,omitempty"`
}

// FromModel converts a ServiceInstance to RedisInstanceOutputObj without credentials.
func (o *RedisInstanceOutputObj) FromModel(inst *model.ServiceInstance) *RedisInstanceOutputObj {
	if o == nil {
		o = &RedisInstanceOutputObj{}
	}

	o.ID = inst.ID.Hex()
	o.Name = inst.Name
	o.ServiceName = inst.ServiceName
	o.ProviderType = inst.ProviderType
	o.ScopeType = string(inst.ScopeType)
	o.ScopeValues = inst.ScopeValues
	o.WorkspaceID = inst.WorkspaceID
	o.UsedAppIDs = []string{}
	o.Config = redisConfigFromMap(inst.Config)
	o.Status = string(inst.Status)
	o.Message = inst.Message
	o.Operator = inst.Operator
	o.Description = inst.Description
	o.CreatedAt = inst.CreatedAt.UTC().Format(time.RFC3339)
	o.UpdatedAt = inst.UpdatedAt.UTC().Format(time.RFC3339)
	return o
}

// WithUsedAppIDs sets the reverse-lookup app IDs that reference this instance.
func (o *RedisInstanceOutputObj) WithUsedAppIDs(appIDs []string) *RedisInstanceOutputObj {
	if o == nil {
		return o
	}
	if appIDs == nil {
		appIDs = []string{}
	}
	o.UsedAppIDs = appIDs
	return o
}

func redisConfigFromMap(cfg map[string]any) RedisInstanceConfigOutput {
	if cfg == nil {
		return RedisInstanceConfigOutput{}
	}
	return RedisInstanceConfigOutput{
		ClusterID:   cast.ToInt(cfg["clusterID"]),
		ClusterName: cast.ToString(cfg["clusterName"]),
		ClusterType: cast.ToString(cfg["clusterType"]),
		DBVersion:   cast.ToString(cfg["dbVersion"]),
		Region:      cast.ToString(cfg["region"]),
		Domain:      cast.ToString(cfg["domain"]),
		Port:        cast.ToInt(cfg["port"]),
		BkBizID:     cast.ToInt(cfg["bkBizID"]),
	}
}
