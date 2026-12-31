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

package env

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	wscluster "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/gvr"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/trafficmanager"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const featureEnvNamePrefix = "feat"

// ErrInvalidFeatureEnvInput 表示创建特性环境的入参不符合业务约束。
var ErrInvalidFeatureEnvInput = errors.New("invalid feature environment input")

// NsType 特性环境的命名空间类型，决定创建时新建独立命名空间还是复用来源环境的命名空间。
type NsType string

const (
	// NsTypeIndependent 新建独立的命名空间
	NsTypeIndependent NsType = "independent"
	// NsTypeShared 复用来源环境的命名空间，资源名带平台生成的 resPrefix 前缀
	NsTypeShared NsType = "shared"
)

// ApmBindMode 创建特性环境时的 APM 关联方式，默认为 ApmBindModeSource。
type ApmBindMode string

const (
	// ApmBindModeNone 不关联 APM
	ApmBindModeNone ApmBindMode = "none"
	// ApmBindModeSource 关联来源环境的 APM，来源环境未关联 APM 时跳过
	ApmBindModeSource ApmBindMode = "source"
)

// featureEnvCleanupTimeout 限制创建失败后的清理耗时，清理运行在与请求解绑的 context 上。
const featureEnvCleanupTimeout = 10 * time.Second

// 特性环境托管 namespace 使用的 labels，与 GPA / PortPool 等资源保持同一套命名约定。
const (
	FeatureEnvNSLabelWorkspaceID = "io.tencent.bkms.workspace-id"
	FeatureEnvNSLabelEnvName     = "io.tencent.bkms.env-name"
	FeatureEnvNSLabelAppID       = "io.tencent.bkms.app-id"
	FeatureEnvNSLabelController  = "io.tencent.bkms.controller"
	FeatureEnvNSControllerValue  = "bkms-feature-env"
)

// FeatureEnvService 负责特性环境领域动作。
type FeatureEnvService struct {
	db                   *mongo.Database
	indexCounter         *store.Counter
	envVarStore          FeatureEnvVarStore
	appSpecInitializer   FeatureEnvAppSpecInitializer
	apmBinder            FeatureEnvApmBinder
	namespaceInitializer FeatureEnvNamespaceInitializer
	trafficManager       trafficmanager.TrafficManager
}

// FeatureEnvVarStore 提供创建特性环境时的变量复制，避免环境模块依赖变量模块。
type FeatureEnvVarStore interface {
	// CopyEnvVars 将来源环境的自定义变量复制到新环境，保留描述与敏感标记。
	// 复制失败时可能留下部分副本，由调用方执行环境删除 Hook 清理。
	CopyEnvVars(ctx context.Context, source, target model.Environment) error
}

// FeatureEnvAppSpecInitializer 按工作空间的应用默认配置（AppSpec 规则）为新建的
// 特性环境生成初始环境级 AppSpec（仅规则命中的 section，无命中则不写入）。
// 抽象为接口以保持环境域不反向依赖 workload 层的规则包（直接引用会成 import cycle）。
type FeatureEnvAppSpecInitializer interface {
	// Initialize 按 env.Type 匹配应用默认配置规则，写入特性环境的初始环境级 AppSpec。
	// app 用于解析开发模式的能力声明（工作路径等）；失败时由调用方回滚已创建的环境。
	Initialize(ctx context.Context, app *bkmsapp.Application, env *model.Environment) error
}

// FeatureEnvApmBinder 提供特性环境的 APM 关联与解绑，避免环境模块依赖监控模块。
type FeatureEnvApmBinder interface {
	// InheritApm 将来源环境的 APM 关联到新环境，并写入 APM 内置环境变量；来源环境未关联 APM 时跳过。
	// 关联失败时可能留下部分数据，由调用方回滚清理。
	InheritApm(ctx context.Context, source, target model.Environment) error
	// UnbindApm 解除环境与 APM 的关联并移除 APM 内置环境变量，未关联 APM 时视为成功。
	UnbindApm(ctx context.Context, env *model.Environment) error
}

// FeatureEnvNamespaceInitializer 负责初始化特性环境使用的 Kubernetes namespace。
type FeatureEnvNamespaceInitializer interface {
	// Initialize 以空间身份初始化某个集群内的特定命名空间，并写入 ownerLabels 作为托管标识。
	Initialize(ctx context.Context, workspaceID, clusterID, namespace string, ownerLabels map[string]string) error
}

type featureEnvNamespaceInitializer struct{}

var _ FeatureEnvNamespaceInitializer = &featureEnvNamespaceInitializer{}

// NewFeatureEnvNamespaceInitializer 创建 Kubernetes namespace 初始化器。
func NewFeatureEnvNamespaceInitializer() FeatureEnvNamespaceInitializer {
	return &featureEnvNamespaceInitializer{}
}

// Initialize 在目标集群中创建特性环境独占的命名空间。
//
// 若命名空间已存在（AlreadyExists），视为成功并打 warning 日志。
func (*featureEnvNamespaceInitializer) Initialize(
	ctx context.Context, workspaceID, clusterID, namespace string, ownerLabels map[string]string,
) error {
	clusterCfg, err := cluster.NewConfigForWorkspace(ctx, workspaceID, clusterID)
	if err != nil {
		return errors.Wrap(err, "build cluster config")
	}
	client := k8sclient.NewWithGVR(clusterCfg, gvr.NS)
	manifest := map[string]any{
		"apiVersion": "v1",
		"kind":       k8skind.NS,
		"metadata": map[string]any{
			"name":   namespace,
			"labels": maps.Clone(ownerLabels),
		},
	}

	_, err = client.Create(ctx, "", manifest, metav1.CreateOptions{})
	if errors.Is(err, k8sclient.ErrResourceAlreadyExists) {
		log.WarnAttrs(ctx, "feature env namespace already exists, treat as success",
			slog.String("cluster_id", clusterID),
			slog.String("namespace", namespace),
		)
		return nil
	}
	return err
}

// featureEnvOwnerLabels 构造特性环境 namespace 的托管 labels。
func featureEnvOwnerLabels(env *model.Environment) map[string]string {
	return map[string]string{
		FeatureEnvNSLabelWorkspaceID: env.WorkspaceID,
		FeatureEnvNSLabelEnvName:     env.Name,
		FeatureEnvNSLabelAppID:       env.OwnerAppID,
		FeatureEnvNSLabelController:  FeatureEnvNSControllerValue,
	}
}

// CreateFeatureEnvInput 描述创建特性环境所需的核心输入。
type CreateFeatureEnvInput struct {
	// App 是特性环境所属的应用
	App *bkmsapp.Application `validate:"required"`
	// SourceEnv 是特性环境的来源环境
	SourceEnv *model.Environment `validate:"required"`

	// DisplayName 是特性环境的展示名，其他的 name 等将由程序自动生成，不允许自定义
	DisplayName string `validate:"trim_not_blank"`
	// Creator 是特性环境的创建者
	Creator string
	// CopyEnvVars 决定是否在创建时复制来源环境的自定义变量；默认不复制
	CopyEnvVars bool
	// ApmBindMode 决定是否关联来源环境的 APM；为空时默认关联（ApmBindModeSource）
	ApmBindMode ApmBindMode `validate:"omitempty,oneof=none source"`
	// NsType 命名空间类型，必须显式指定。为 NsTypeShared 时不新建命名空间，
	// 而是生成 resPrefix 作为资源名前缀，与来源环境共存于同一命名空间
	NsType NsType `validate:"required,oneof=independent shared"`
}

// NewFeatureEnvService 创建特性环境服务。
func NewFeatureEnvService(
	db *mongo.Database,
	envVarStore FeatureEnvVarStore,
	appSpecInitializer FeatureEnvAppSpecInitializer,
	apmBinder FeatureEnvApmBinder,
	namespaceInitializer FeatureEnvNamespaceInitializer,
) *FeatureEnvService {
	return &FeatureEnvService{
		db:                   db,
		indexCounter:         model.NewFeatureEnvCounter(db),
		envVarStore:          envVarStore,
		appSpecInitializer:   appSpecInitializer,
		apmBinder:            apmBinder,
		namespaceInitializer: namespaceInitializer,
		trafficManager:       trafficmanager.New(),
	}
}

// validateIndependentNamespace 集群 Token 由空间登记时（bcs.clusterTokenSource 为 workspace），来源环境位于共享集群
// 或集群未接入空间的特性环境只能复用来源环境的命名空间（NsTypeShared）。
//
// BCS 网关对非 admin 用户只允许查看、列出共享集群上的命名空间，空间配置的 Token 新建命名空间会被拒绝；
// 使用平台 Token 时（通常为 BCS admin，不受此限制）不校验。
// 本校验在落库前执行，只拦截可预先判断的情况；Token 无权限等只能在创建命名空间时发现的错误，
// 由 Create 在落库后回滚环境记录。
// 集群未接入时透传 ErrClusterNotRegistered，由全局错误规则提示用户先在集群管理中接入集群
func (s *FeatureEnvService) validateIndependentNamespace(ctx context.Context, input CreateFeatureEnvInput) error {
	clusterID := input.SourceEnv.Cluster.ClusterID
	if !config.WorkspaceClusterTokensEnabled() || clusterID == "" {
		return nil
	}
	wc, err := wscluster.NewWorkspaceClusterMgr(s.db, input.App.WorkspaceID).Get(ctx, clusterID)
	if err != nil {
		return errors.Wrapf(err, "get workspace cluster %s of source environment %s", clusterID, input.SourceEnv.Name)
	}
	if wc.IsShared {
		return errors.Wrapf(
			ErrInvalidFeatureEnvInput,
			"source environment %s is on shared cluster %s, nsType must be %s",
			input.SourceEnv.Name, clusterID, NsTypeShared,
		)
	}
	return nil
}

// ListAppFeatEnvs 获取应用的全部特性环境及其可用的来源标准环境。
//
// Returns:
//
//	特性环境切片，map[envName]sourceEnv；存在特性环境时不允许删除来源环境，但为兼容历史/异常孤儿数据，map 仍不强假设包含每个特性环境。
func ListAppFeatEnvs(
	ctx context.Context,
	db *mongo.Database,
	app *bkmsapp.Application,
) ([]model.Environment, map[string]*model.Environment, error) {
	featureEnvs, err := store.Of(db, model.EnvMeta).List(ctx, model.FeatEnvsOf(app.ID), model.NewestFirst())
	if err != nil {
		return nil, nil, errors.Wrap(err, "list app feature environments")
	}
	if len(featureEnvs) == 0 {
		return featureEnvs, map[string]*model.Environment{}, nil
	}

	// 构建来源环境的 map
	standardEnvs, err := store.Of(db, model.EnvMeta).List(ctx, model.StdEnvsIn(app.WorkspaceID))
	if err != nil {
		return nil, nil, errors.Wrap(err, "list feature environment sources")
	}

	standardEnvByID := make(map[string]*model.Environment, len(standardEnvs))
	for i := range standardEnvs {
		standardEnvByID[standardEnvs[i].ID.Hex()] = &standardEnvs[i]
	}
	sourceEnvByFeatEnvName := make(map[string]*model.Environment, len(featureEnvs))
	for _, featureEnv := range featureEnvs {
		if sourceEnv, ok := standardEnvByID[featureEnv.SourceEnvID.Hex()]; ok {
			sourceEnvByFeatEnvName[featureEnv.Name] = sourceEnv
		}
	}
	return featureEnvs, sourceEnvByFeatEnvName, nil
}

// Create 根据应用、来源环境和展示名称创建特性环境记录。
//
// 关键约束：
// - sourceEnv 必须是应用可见的标准环境，且与应用属于同一个 workspace；
// - name / namespace 由平台按 feat-<appID>-<index> 自动生成，调用方不能指定；
// - 集群的 namespace 也是自动生成，并在创建时同步初始化；初始化失败时回滚环境记录并返回错误；
// - NsType 为 NsTypeShared 时改为复用来源环境的 namespace，不创建 namespace，并生成 resPrefix 区分资源；
// - 按需复制来源环境的自定义变量；之后双方独立修改，不持续同步；
// - 默认关联来源环境的 APM；之后来源环境改绑或解绑 APM，不影响特性环境；
func (s *FeatureEnvService) Create(ctx context.Context, input CreateFeatureEnvInput) (*model.Environment, error) {
	if err := validate.Struct(input); err != nil {
		return nil, errors.Wrapf(
			ErrInvalidFeatureEnvInput,
			"validate create feature environment input: %v", formatError(err),
		)
	}
	if err := input.App.CheckVisibleEnv(input.SourceEnv); err != nil {
		return nil, errors.Wrapf(ErrInvalidFeatureEnvInput, "validate source environment visibility: %v", err)
	}
	if input.NsType == NsTypeShared {
		if err := validateShareSourceNamespace(input); err != nil {
			return nil, err
		}
	} else if err := s.validateIndependentNamespace(ctx, input); err != nil {
		return nil, err
	}

	index, err := s.indexCounter.Next(ctx, input.App.ID)
	if err != nil {
		return nil, errors.Wrap(err, "allocate feature environment index")
	}
	// 特性环境的内部 name 与 namespace 使用同一套规则生成，确保在工作空间内稳定唯一。
	name := fmt.Sprintf("%s-%s-%d", featureEnvNamePrefix, input.App.ID, index)
	env := &model.Environment{
		Name:        name,
		DisplayName: strings.TrimSpace(input.DisplayName),
		Type:        input.SourceEnv.Type,
		WorkspaceID: input.App.WorkspaceID,
		Kind:        model.EnvironmentKindFeature,
		OwnerAppID:  input.App.ID,
		SourceEnvID: input.SourceEnv.ID,
		Cluster: model.BizCluster{
			ProjectCode:  input.SourceEnv.Cluster.ProjectCode,
			ClusterID:    input.SourceEnv.Cluster.ClusterID,
			ClusterType:  input.SourceEnv.Cluster.ClusterType,
			Namespace:    name,
			IsFederation: input.SourceEnv.Cluster.IsFederation,
		},
		Creator: input.Creator,
	}

	if input.NsType == NsTypeShared {
		env.Cluster.Namespace = input.SourceEnv.Cluster.Namespace
		err = s.createEnvWithResourcePrefix(ctx, env, input.SourceEnv)
	} else {
		err = s.createEnv(ctx, env)
	}
	if err != nil {
		return nil, err
	}

	// 按工作空间级规则（匹配继承的环境类型）为特性环境生成初始环境级 AppSpec，
	// 与标准环境在应用创建时物化规则的行为保持一致；无规则命中时不写入。
	if err = s.appSpecInitializer.Initialize(ctx, input.App, env); err != nil {
		return nil, s.rollbackCreatedEnv(ctx, *env, errors.Wrapf(
			err, "initialize app spec for feature environment %s", env.Name,
		))
	}

	if input.CopyEnvVars {
		if err = s.copyEnvVars(ctx, *input.SourceEnv, *env); err != nil {
			return nil, err
		}
	}
	// 默认关联来源环境的 APM，显式指定 none 时不关联
	if input.ApmBindMode != ApmBindModeNone {
		if err = s.apmBinder.InheritApm(ctx, *input.SourceEnv, *env); err != nil {
			return nil, s.rollbackCreatedEnv(ctx, *env, errors.Wrapf(
				err, "inherit APM of environment %s for feature environment %s", input.SourceEnv.Name, env.Name,
			))
		}
	}
	// 复用的 namespace 属于来源环境，不由特性环境初始化或托管。
	if env.SharesNamespace() {
		return env, nil
	}

	// 先落库再创建 namespace：避免 K8s 成功而 Mongo 失败时留下无法通过环境记录回收的孤儿 namespace。
	if err = s.namespaceInitializer.Initialize(
		ctx,
		env.WorkspaceID,
		env.Cluster.ClusterID,
		env.Cluster.Namespace,
		featureEnvOwnerLabels(env),
	); err != nil {
		metrics.FeatureEnvNamespaceInitFailed()
		return nil, s.rollbackCreatedEnv(ctx, *env, errors.Wrapf(
			err, "initialize namespace %s on cluster %s for feature environment %s",
			env.Cluster.Namespace, env.Cluster.ClusterID, env.Name,
		))
	}
	return env, nil
}

// createEnv 校验 cluster+namespace+nsSharing.resPrefix 未被占用后落库特性环境记录。
func (s *FeatureEnvService) createEnv(ctx context.Context, env *model.Environment) error {
	if conflictErr := findClusterNamespaceOccupant(
		ctx, s.db, env.Cluster, env.NsSharing.ResPrefix, bson.NilObjectID,
	); conflictErr != nil {
		return errors.Wrap(conflictErr, "check feature environment cluster namespace conflict")
	}

	if err := store.Of(s.db, model.EnvMeta).Create(ctx, env); err != nil {
		err = rewriteWriteErrIfClusterOccupied(
			ctx, s.db, env.Cluster, env.NsSharing.ResPrefix, bson.NilObjectID, err,
		)
		return errors.Wrap(err, "create feature environment")
	}
	return nil
}

// copyEnvVars 复制来源环境的变量，失败时回滚目标环境。
func (s *FeatureEnvService) copyEnvVars(ctx context.Context, source, target model.Environment) error {
	err := s.envVarStore.CopyEnvVars(ctx, source, target)
	if err == nil {
		return nil
	}
	return s.rollbackCreatedEnv(ctx, target, errors.Wrapf(
		err, "copy variables from environment %s to feature environment %s", source.Name, target.Name,
	))
}

// rollbackCreatedEnv 在创建流程失败后通过删除 Hook 清理依赖并删除环境记录，返回 cause 或清理失败的错误。
//
// 请求取消后仍尝试清理；清理失败时保留环境，便于通过正常删除流程重试。
func (s *FeatureEnvService) rollbackCreatedEnv(ctx context.Context, env model.Environment, cause error) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), featureEnvCleanupTimeout)
	defer cancel()
	if cleanupErr := runDeleteHooks(cleanupCtx, env); cleanupErr != nil {
		return errors.Wrapf(
			cleanupErr,
			"%v; clean up dependencies for feature environment %s (id: %s); delete this environment before retrying",
			cause,
			env.Name,
			env.ID.Hex(),
		)
	}
	if cleanupErr := s.apmBinder.UnbindApm(cleanupCtx, &env); cleanupErr != nil {
		return errors.Wrapf(
			cleanupErr,
			"%v; clean up APM binding of feature environment %s (id: %s); delete this environment before retrying",
			cause, env.Name, env.ID.Hex(),
		)
	}
	if cleanupErr := store.Of(s.db, model.EnvMeta).
		DeleteIfExists(cleanupCtx, store.ByID(env.ID)); cleanupErr != nil {
		return errors.Wrapf(
			cleanupErr,
			"%v; delete feature environment %s (id: %s); delete this environment before retrying",
			cause,
			env.Name,
			env.ID.Hex(),
		)
	}
	return cause
}

func validateCreateFeatureEnvInputStruct(sl validator.StructLevel) {
	input := sl.Current().Interface().(CreateFeatureEnvInput)
	if input.App == nil || input.SourceEnv == nil {
		return
	}

	if input.SourceEnv.IsFeatureEnv() {
		sl.ReportError(input.SourceEnv.Kind, "SourceEnv", "sourceEnv", "standard_env", "")
	}
	if input.SourceEnv.WorkspaceID != input.App.WorkspaceID {
		sl.ReportError(
			input.SourceEnv.WorkspaceID,
			"SourceEnv",
			"sourceEnv",
			"same_workspace",
			"",
		)
	}
}
