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

// PolarisPlatformManager 封装北极星平台服务的创建、删除和实例查询。

package polaris

import (
	"context"
	"fmt"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice"
	depsvcmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/model"
	depprovider "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider"
	polarisprovider "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	polarisInfra "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const (
	// 默认等待服务就绪的超时时间
	defaultWaitReadyTimeout = 60 * time.Second
	// 导入服务联通性校验超时：需求要求 10s 内返回成功或失败
	importedServiceCheckTimeout = 10 * time.Second
	polarisDepServicePlan       = "default"
)

// CreatePolarisServiceParams 创建北极星服务的参数
type CreatePolarisServiceParams struct {
	// AccessPoint 服务所在的北极星接入点
	AccessPoint        *accesspoint.AccessPoint
	PolarisName        string
	PolarisNamespace   string
	Operator           string // 北极星负责人/操作人
	WorkspaceID        string
	AppID              string
	ScopeEnvNames      []string
	EnableWeightFactor bool
}

// CreatePolarisServiceResult 创建北极星服务的结果
type CreatePolarisServiceResult struct {
	ServiceInstanceID bson.ObjectID
	Token             string
}

// UpdateServiceParams 同步到北极星服务的字段。nil 表示该字段不改。
type UpdateServiceParams struct {
	Owners *string
	// EnableWeightFactor true 写入固定公式，false 删除两项。
	EnableWeightFactor *bool
}

// PolarisPlatformManager 北极星平台服务管理器，封装创建和删除能力。
//
// 北极星 OpenAPI 请求都发往服务所在的接入点：创建与导入由调用方传入接入点，
// 平台创建服务的更新与删除按依赖服务实例上记录的接入点解析，不按环境当前的集群绑定解析
type PolarisPlatformManager struct {
	db       *mongo.Database
	resolver accesspoint.Resolver
}

// NewPolarisPlatformManager 创建北极星平台管理器。
func NewPolarisPlatformManager(db *mongo.Database) *PolarisPlatformManager {
	return &PolarisPlatformManager{db: db, resolver: accesspoint.NewResolver(db)}
}

// CreateService 由平台创建北极星服务
// 该方法会同步等待服务就绪后返回
func (m *PolarisPlatformManager) CreateService(
	ctx context.Context,
	params *CreatePolarisServiceParams,
) (*CreatePolarisServiceResult, error) {
	if params.Operator == "" {
		return nil, errors.New("operator is required when creating new polaris service")
	}

	// 按需创建 ServiceManager
	svcMgr := depservice.New(m.db)

	var metadata map[string]string
	if params.EnableWeightFactor {
		metadata = weightFactorMetadata()
	}

	// 调用 depservice 创建北极星服务
	instID, err := svcMgr.CreateServiceInstance(ctx, &depservice.CreateServiceInstanceParams{
		// NOTE: 依赖服务名称存在唯一索引。这里增加随机字符串，避免首次创建失败后，影响后续创建
		Name:        fmt.Sprintf("%s-%s-%s", params.PolarisNamespace, params.PolarisName, stringx.Random(5)),
		ServiceName: "polaris",
		PlanName:    "default",
		ScopeType:   depsvcmodel.ScopeTypeWorkspace,
		WorkspaceID: params.WorkspaceID,
		Operator:    auth.MustGetUser(ctx).ID,
		Params: &polarisprovider.CreateParams{
			PolarisName:      params.PolarisName,
			PolarisNamespace: params.PolarisNamespace,
			Owners:           params.Operator,
			Metadata:         metadata,
			AccessPointID:    params.AccessPoint.ID,
		},
	}, depservice.WithPlanConfig(planConfigOf(params.AccessPoint)))
	if err != nil {
		return nil, errors.Wrap(err, "create polaris service instance")
	}

	// 等待服务就绪
	inst, err := m.waitForInstanceReady(ctx, svcMgr, instID, defaultWaitReadyTimeout)
	if err != nil {
		return &CreatePolarisServiceResult{ServiceInstanceID: instID},
			errors.Wrap(err, "wait for service instance ready")
	}

	// 从 Credentials 或 Config 中提取 token
	token := m.extractToken(inst)
	if token == "" {
		return &CreatePolarisServiceResult{ServiceInstanceID: instID},
			errors.New("failed to get token from service instance")
	}

	return &CreatePolarisServiceResult{
		ServiceInstanceID: instID,
		Token:             token,
	}, nil
}

// DeleteServiceParams 删除北极星服务的参数
type DeleteServiceParams struct {
	ServiceInstanceID bson.ObjectID
	AppID             string
}

// DeleteService 删除由平台创建的北极星服务
func (m *PolarisPlatformManager) DeleteService(
	ctx context.Context,
	params *DeleteServiceParams,
) error {
	if params.ServiceInstanceID.IsZero() {
		return nil // 没有关联的服务实例，无需删除
	}

	// 按需创建 ServiceManager
	svcMgr := depservice.New(m.db)

	ap, err := m.resolveInstanceAccessPoint(ctx, svcMgr, params.ServiceInstanceID)
	if err != nil {
		return err
	}
	if err = svcMgr.DeleteServiceInstance(
		ctx, params.ServiceInstanceID, depservice.WithPlanConfig(planConfigOf(ap)),
	); err != nil {
		return errors.Wrap(err, "delete polaris service instance")
	}

	return nil
}

// UpdateService 将平台创建的北极星服务字段同步到北极星侧，一次 PUT。
func (m *PolarisPlatformManager) UpdateService(
	ctx context.Context,
	config *PolarisConfig,
	params *UpdateServiceParams,
) error {
	svcMgr := depservice.New(m.db)
	ap, err := m.resolveInstanceAccessPoint(ctx, svcMgr, config.DepSvcInstID)
	if err != nil {
		return err
	}
	if err = svcMgr.UpdateServiceInstance(
		ctx, config.DepSvcInstID, toPolarisUpdateParams(params), depservice.WithPlanConfig(planConfigOf(ap)),
	); err != nil {
		return errors.Wrap(err, "update polaris service")
	}
	return nil
}

// GetService 只读查询接入点上的北极星线上服务信息，不校验 Token。
func (m *PolarisPlatformManager) GetService(
	ctx context.Context,
	ap *accesspoint.AccessPoint,
	name, namespace string,
) (*RemotePolarisService, error) {
	ctx, cancel := context.WithTimeout(ctx, importedServiceCheckTimeout)
	defer cancel()

	p, err := m.importedProvider(ctx, ap)
	if err != nil {
		return nil, err
	}
	svc, err := p.GetService(ctx, name, namespace)
	if err != nil {
		return nil, errors.Wrap(err, "get polaris service")
	}
	return toRemotePolarisService(svc), nil
}

// GetImportedService 查询接入点上要导入的北极星服务并返回线上服务信息。
// 接入点要求服务 Token 时同时校验 Token 可写；不要求时只检查服务存在，平台用接入点 Token 访问
func (m *PolarisPlatformManager) GetImportedService(
	ctx context.Context,
	ap *accesspoint.AccessPoint,
	name, namespace, token string,
) (*RemotePolarisService, error) {
	ctx, cancel := context.WithTimeout(ctx, importedServiceCheckTimeout)
	defer cancel()

	p, err := m.importedProvider(ctx, ap)
	if err != nil {
		return nil, err
	}
	var svc *polarisprovider.RemoteService
	if ap.Capabilities.ServiceTokenRequired {
		svc, err = p.GetAndValidateService(ctx, name, namespace, token)
	} else {
		svc, err = p.GetService(ctx, name, namespace)
	}
	if err != nil {
		return nil, errors.Wrap(err, "get imported polaris service")
	}
	return toRemotePolarisService(svc), nil
}

// UpdateImportedService 用用户 Token 把权重因子等字段写回接入点上已有的北极星服务。
func (m *PolarisPlatformManager) UpdateImportedService(
	ctx context.Context,
	ap *accesspoint.AccessPoint,
	name, namespace, token string,
	params *UpdateServiceParams,
) error {
	p, err := m.importedProvider(ctx, ap)
	if err != nil {
		return err
	}
	if err = p.UpdateInstance(
		ctx,
		"",
		nil,
		map[string]any{
			"polarisName":      name,
			"polarisNamespace": namespace,
			"token":            token,
		},
		toPolarisUpdateParams(params),
	); err != nil {
		return errors.Wrap(err, "update imported polaris service")
	}
	return nil
}

// ListPolarisServiceInstances 根据应用和环境获取所有生效北极星服务的实例，每个配置从它固定的接入点查询。
func (m *PolarisPlatformManager) ListPolarisServiceInstances(
	ctx context.Context,
	appID, envName string,
) ([]*PolarisServiceInstances, error) {
	activeConfigs, err := ListByEnv(ctx, m.db, appID, envName)
	if err != nil {
		return nil, errors.Wrap(err, "list polaris configs")
	}

	// 同一应用环境下的配置通常固定在同一个接入点上，按接入点 ID 只解析一次
	accessPoints := make(map[string]*accesspoint.AccessPoint)
	result := make([]*PolarisServiceInstances, 0, len(activeConfigs))
	for _, config := range activeConfigs {
		ap, ok := accessPoints[config.AccessPointID]
		if !ok {
			if ap, err = m.resolver.ResolveForPolarisConfig(ctx, config); err != nil {
				return nil, errors.Wrapf(err, "resolve access point of polaris config %s", config.Name)
			}
			accessPoints[config.AccessPointID] = ap
		}
		instances, err := polarisInfra.GetInstances(
			ctx, ap.SDKEndpoint(), config.PolarisNamespace, config.PolarisName,
		)
		if err != nil {
			return nil, errors.Wrapf(
				err,
				"get polaris instances for service %s/%s",
				config.PolarisNamespace,
				config.PolarisName,
			)
		}
		if len(instances) == 0 {
			continue
		}
		result = append(result, &PolarisServiceInstances{
			ServiceNamespace: config.PolarisNamespace,
			ServiceName:      config.PolarisName,
			ServicePort:      config.ServicePort,
			Instances:        instances,
		})
	}
	return result, nil
}

func (m *PolarisPlatformManager) waitForInstanceReady(
	ctx context.Context,
	svcMgr *depservice.ServiceManager,
	instID bson.ObjectID,
	timeout time.Duration,
) (*depsvcmodel.ServiceInstance, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	log.Debugf(ctx, "waiting for polaris service instance(id:%s) to be ready, timeout: %v", instID, timeout)

	for {
		select {
		case <-ctx.Done():
			return nil, errors.Errorf("timeout waiting for service instance ready after %v", timeout)
		case <-ticker.C:
			inst, err := svcMgr.GetServiceInstance(ctx, instID)
			if err != nil {
				return nil, errors.Wrap(err, "get service instance")
			}

			switch inst.Status {
			case depsvcmodel.AvailableStatus:
				log.Debugf(ctx, "polaris service instance(id:%s) is ready", instID)
				return inst, nil
			case depsvcmodel.CreateFailedStatus, depsvcmodel.UnavailableStatus:
				return nil, errors.Errorf("service instance creation failed: %s", inst.Message)
			case depsvcmodel.ProvisioningStatus:
				// 继续等待
				log.Debugf(ctx, "polaris service instance(id:%s) is still provisioning", instID)
			default:
				log.Warnf(ctx, "unknown service instance status: %s", inst.Status)
			}
		}
	}
}

func (m *PolarisPlatformManager) extractToken(inst *depsvcmodel.ServiceInstance) string {
	if token, ok := inst.Credentials["token"].(string); ok && token != "" {
		return token
	}
	return ""
}

// importedProvider 构造访问接入点 OpenAPI 的 provider，方案配置按接入点覆盖，见 planConfigOf
func (m *PolarisPlatformManager) importedProvider(
	ctx context.Context, ap *accesspoint.AccessPoint,
) (*polarisprovider.Provider, error) {
	svc, err := store.Of(m.db, depsvcmodel.ServiceMeta).Get(ctx, depsvcmodel.ByName(depprovider.ServiceNamePolaris))
	if err != nil {
		return nil, errors.Wrap(err, "get polaris dependency service")
	}
	plan, err := svc.GetPlanByName(polarisDepServicePlan)
	if err != nil {
		return nil, errors.Wrap(err, "get polaris dependency service plan")
	}
	p, err := polarisprovider.NewProvider(lo.Assign(plan.Config, planConfigOf(ap)))
	if err != nil {
		return nil, errors.Wrapf(err, "create polaris provider for access point %s", ap.ID)
	}
	return p, nil
}

// resolveInstanceAccessPoint 按依赖服务实例上记录的接入点解析，存量实例没有记录，按平台托管接入点处理
func (m *PolarisPlatformManager) resolveInstanceAccessPoint(
	ctx context.Context, svcMgr *depservice.ServiceManager, instID bson.ObjectID,
) (*accesspoint.AccessPoint, error) {
	inst, err := svcMgr.GetServiceInstance(ctx, instID)
	if err != nil {
		return nil, errors.Wrapf(err, "get polaris service instance %s", instID.Hex())
	}
	instCfg, err := polarisprovider.ParseInstConfig(inst.Config)
	if err != nil {
		return nil, errors.Wrapf(err, "parse config of polaris service instance %s", instID.Hex())
	}
	accessPointID := lo.CoalesceOrEmpty(instCfg.AccessPointID, accesspoint.PlatformID)
	ap, err := m.resolver.ResolveByID(ctx, inst.WorkspaceID, accessPointID)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve polaris access point of service instance %s", instID.Hex())
	}
	return ap, nil
}

// planConfigOf 按接入点覆盖 depservice 北极星方案的配置：OpenAPI 地址、鉴权 Token 与地址是否可信。
// 平台托管接入点的 OpenAPI 地址就取自该方案、没有 Token，覆盖后与原方案配置一致
func planConfigOf(ap *accesspoint.AccessPoint) map[string]any {
	cfg := &polarisprovider.Config{BaseURL: ap.OpenAPIBaseURL, Token: ap.Token, Untrusted: ap.Untrusted()}
	return cfg.ToMap()
}

func toRemotePolarisService(svc *polarisprovider.RemoteService) *RemotePolarisService {
	if svc == nil {
		return nil
	}
	metadata := svc.Metadata
	if metadata == nil {
		metadata = map[string]string{}
	}
	return &RemotePolarisService{
		Name:               svc.Name,
		Namespace:          svc.Namespace,
		Owners:             svc.Owners,
		Metadata:           metadata,
		Ctime:              svc.Ctime,
		Mtime:              svc.Mtime,
		Revision:           svc.Revision,
		PlatformID:         svc.PlatformID,
		EnableWeightFactor: enableWeightFactorFromMetadata(metadata),
	}
}

func toPolarisUpdateParams(params *UpdateServiceParams) *polarisprovider.UpdateParams {
	update := &polarisprovider.UpdateParams{}
	if params == nil {
		return update
	}
	if params.Owners != nil {
		update.Owners = *params.Owners
	}
	if params.EnableWeightFactor != nil {
		if *params.EnableWeightFactor {
			update.Metadata = weightFactorMetadata()
		} else {
			update.MetadataKeysToDelete = weightFactorMetadataKeys()
		}
	}
	return update
}
