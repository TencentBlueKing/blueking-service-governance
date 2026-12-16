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

package bkci

import (
	"context"
	stderrors "errors"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/tof"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// ErrProjectCodeAlreadyUsed 项目 Code 已存在但不属于指定工作空间（项目与工作空间是一对一绑定的关系）
var ErrProjectCodeAlreadyUsed = errors.New("project code already used")

// ErrWorkspaceAlreadyHasProject 工作空间已经绑定了另一个蓝盾项目，不能再绑定不同的项目
var ErrWorkspaceAlreadyHasProject = errors.New("workspace already has a bkci project")

// ErrBuildTriggerPipelineRequireEnsure 触发专用流水线必须通过 TriggerPipelineManager.Ensure 创建
// Initialize 不会注入回调 URL/凭证，也不能生成带 appID 的显示名，因此禁止走该创建路径
var ErrBuildTriggerPipelineRequireEnsure = errors.New(
	"build-trigger pipeline must be created via TriggerPipelineManager.Ensure",
)

// ProjectManager 蓝盾项目管理
type ProjectManager struct {
	db          *mongo.Database
	workspaceID string
}

// NewProjectManager ...
func NewProjectManager(db *mongo.Database, workspaceID string) *ProjectManager {
	return &ProjectManager{db: db, workspaceID: workspaceID}
}

// Initialize 为工作空间新建 / 绑定蓝盾项目
// 重要：
//  1. ctx 中应该携带 username 和 ticket
//  2. 如果没指定 projectCode，则使用默认规则生成（bkms-{workspaceID})
//  3. 多租户模式下 projectCode 会补齐租户前缀（{tenantID}.{projectCode}），入库的是蓝盾侧的项目 Code
func (m *ProjectManager) Initialize(
	ctx context.Context,
	projectCode, obsProductID, obsProductName string,
) (*Project, error) {
	// 如果没有指定 projectCode（使用已有项目），则使用默认规则生成
	if projectCode == "" {
		projectCode = DefaultProjectCode(m.workspaceID)
	}
	projectCode = addBKCIProjectTenantPrefix(ctx, projectCode)

	projStore := store.Of(m.db, ProjectMeta)

	// 1. 检查指定的工作空间是否有关联记录
	if proj, gErr := projStore.Get(ctx, ByWorkspace(m.workspaceID)); gErr != nil &&
		!errors.Is(gErr, ErrProjectNotFound) {
		// DB 查询失败（非记录不存在）需要返回异常
		return nil, errors.Wrapf(gErr, "find workspace %s project", m.workspaceID)
	} else if proj != nil {
		if proj.Code == projectCode {
			// 空间已经关联指定的蓝盾项目，直接返回
			return proj, nil
		}
		// 空间关联的是其他项目，报错
		return nil, errors.Wrapf(
			ErrWorkspaceAlreadyHasProject, "workspace %s already has project %s", m.workspaceID, proj.Code,
		)
	}

	// 2. 检查 projectCode 是否已经被占用。蓝盾项目 Code 全局唯一（code_1 唯一索引不含 tenantID），
	// 只查本租户会漏掉其他租户已绑定的项目，直到写库时才撞上唯一索引
	proj, gErr := projStore.Get(ctx, ByCode(projectCode), store.TenantAll())
	if gErr != nil && !errors.Is(gErr, ErrProjectNotFound) {
		return nil, errors.Wrapf(gErr, "get project %s", projectCode)
	}
	if proj != nil {
		if tenantID, _ := tenant.GetTenantID(ctx); proj.TenantID != tenantID {
			// 不向当前租户暴露其他租户的工作空间
			return nil, errors.Wrapf(ErrProjectCodeAlreadyUsed, "project %s used by another tenant", projectCode)
		}
		return nil, errors.Wrapf(
			ErrProjectCodeAlreadyUsed, "project %s used by workspace %s", projectCode, proj.WorkspaceID,
		)
	}

	// 3. 创建蓝盾项目 & 数据入库
	proj, err := m.createProject(ctx, projectCode, obsProductID, obsProductName)
	if err != nil {
		return nil, errors.Wrapf(err, "create bkci project %s", projectCode)
	}

	return proj, nil
}

// createProject 创建蓝盾项目 & 入库
func (m *ProjectManager) createProject(
	ctx context.Context,
	projectCode, obsProductID, obsProductName string,
) (*Project, error) {
	user := auth.MustGetUser(ctx)

	// 1. 获取蓝盾项目的具体信息（若不存在则创建）
	client, err := bkci.New(user)
	if err != nil {
		return nil, errors.Wrapf(err, "create bkci client")
	}
	bkciProj, err := client.GetProject(ctx, projectCode)
	if err != nil {
		if errors.Is(err, bkci.ObjectNotFound) {
			// 蓝盾项目不存在，走创建逻辑
			if bkciProj, err = m.createBKCIProject(ctx, projectCode, obsProductID, obsProductName); err != nil {
				// 创建还是出错，应该抛出
				return nil, errors.Wrapf(err, "create bkci project %s", projectCode)
			}
		} else {
			// 非项目不存在的错误需要被抛出
			return nil, errors.Wrapf(err, "get bkci project %s", projectCode)
		}
	}

	proj := &Project{
		ID:          bkciProj.ID,
		Code:        bkciProj.Code,
		WorkspaceID: m.workspaceID,
		Creator:     user.ID,
	}

	// 2. 使用 Store 关联工作空间 - 蓝盾项目记录
	if err = store.Of(m.db, ProjectMeta).Create(ctx, proj); err != nil {
		return nil, errors.Wrap(err, "insert bkci project")
	}
	return proj, nil
}

// createBKCIProject 调用蓝盾 API 创建项目，并在项目已存在时容忍、重新拉取项目信息返回。
func (m *ProjectManager) createBKCIProject(
	ctx context.Context,
	projectCode, obsProductID, obsProductName string,
) (*bkci.Project, error) {
	user := auth.MustGetUser(ctx)
	// 1. 先查当前用户的组织信息
	organization, err := tof.GetUserOrganization(ctx, user.ID)
	if err != nil {
		return nil, errors.Wrapf(err, "unable to fetch user %s organization", user.ID)
	}

	// 2. 调用蓝盾 API 创建项目
	client, err := bkci.New(user)
	if err != nil {
		return nil, errors.Wrapf(err, "create bkci client")
	}
	// 创建时传不带租户前缀的 Code，多租户蓝盾会自行加上前缀
	if err = client.CreateProject(
		ctx, trimBKCIProjectTenantPrefix(ctx, projectCode), obsProductID, obsProductName, organization,
	); err != nil {
		// 可能存在下面的情况，都应该容忍
		// 1. RPC 超时取消，导致项目创建后没有记录到 DB
		// 2. 用户指定的是已经存在的蓝盾项目
		if !errors.Is(err, bkci.ProjectAlreadyExist) {
			return nil, errors.Wrapf(err, "create bkci project %s", projectCode)
		}
	}

	// 3. 由于创建项目 API 不会返回对象，因此重新调 API 获取
	project, err := client.GetProject(ctx, projectCode)
	if err != nil {
		return nil, errors.Wrapf(err, "get bkci project after create")
	}
	return project, nil
}

// DefaultProjectCode 生成未指定蓝盾项目时使用的项目 Code。
func DefaultProjectCode(workspaceID string) string {
	return "bkms-" + workspaceID
}

// addBKCIProjectTenantPrefix 为项目 Code 补齐租户前缀，得到蓝盾侧的项目 Code（多租户蓝盾为 {tenantID}.{code}）。
// 已带前缀（如从蓝盾项目列表中选择的已有项目）时原样返回。
func addBKCIProjectTenantPrefix(ctx context.Context, code string) string {
	prefix := getBKCIProjectTenantPrefix(ctx)
	if prefix == "" || strings.HasPrefix(code, prefix) {
		return code
	}
	return prefix + code
}

// trimBKCIProjectTenantPrefix 去掉项目 Code 的租户前缀，是 addBKCIProjectTenantPrefix 的逆操作
func trimBKCIProjectTenantPrefix(ctx context.Context, code string) string {
	return strings.TrimPrefix(code, getBKCIProjectTenantPrefix(ctx))
}

// getBKCIProjectTenantPrefix 返回多租户蓝盾项目 Code 的租户前缀（{tenantID}.），非多租户模式或 ctx 无租户时返回空
func getBKCIProjectTenantPrefix(ctx context.Context) string {
	if config.G == nil || !config.G.Tenant.EnableMultiTenantMode {
		return ""
	}
	tenantID, ok := tenant.GetTenantID(ctx)
	if !ok {
		return ""
	}
	return tenantID + "."
}

// PipelineManager 蓝盾流水线管理
type PipelineManager struct {
	db          *mongo.Database
	workspaceID string
	// caller 调用蓝盾使用的身份，为空时使用请求用户
	caller *auth.User
}

// NewPipelineManager ...
func NewPipelineManager(db *mongo.Database, workspaceID string) *PipelineManager {
	return &PipelineManager{db: db, workspaceID: workspaceID}
}

// WithCaller 指定调用蓝盾使用的身份，本地记录的创建人仍是请求用户
func (m *PipelineManager) WithCaller(caller auth.User) *PipelineManager {
	m.caller = &caller
	return m
}

// callerOf 返回调用蓝盾使用的身份
func (m *PipelineManager) callerOf(ctx context.Context) auth.User {
	if m.caller != nil {
		return *m.caller
	}
	return auth.MustGetUser(ctx)
}

// Initialize 初始化流水线：不存在则创建，已存在的共享内置类型按模板版本、构建机绑定和官方源同步
//
// 读写模型：读取 Pipeline、PipelineTemplate、Project、BuildNodeBinding，创建或更新 Pipeline
//
// 触发专用流水线（build-trigger-{appID}）与 dockerfile / helm-git-build 刻意分叉，不是循环依赖，
// 而是资源语义不同，不能复用本入口：
//  1. 创建：必须经 TriggerPipelineManager.Ensure（注入回调地址与应用独享凭证、渲染带 appID 的名称）
//  2. 已存在：不走 ensureBuiltinPipeline——该路径不会做 build-trigger 实例期占位符二次渲染，
//     且触发流水线不随模板版本自动升级，其构建机同步由 TriggerPipelineManager.Ensure 与批量同步负责
func (m *PipelineManager) Initialize(ctx context.Context, pipelineType string) (*Pipeline, error) {
	pipelineStore := store.Of(m.db, PipelineMeta)
	pipeline, err := pipelineStore.Get(ctx, ByWorkspaceAndType(m.workspaceID, pipelineType))
	if err != nil {
		if errors.Is(err, ErrPipelineNotFound) {
			if _, ok := ParseBuildTriggerPipelineType(pipelineType); ok {
				return nil, ErrBuildTriggerPipelineRequireEnsure
			}
			return m.createPipeline(ctx, pipelineType)
		}
		return nil, errors.Wrapf(err, "get workspace %s pipeline %s", m.workspaceID, pipelineType)
	}
	// 见函数注释：触发专用已存在则原样返回，不做模板版本滚动
	if _, ok := ParseBuildTriggerPipelineType(pipelineType); ok {
		return pipeline, nil
	}
	if !m.isBuiltinPipelineType(pipelineType) {
		return pipeline, nil
	}

	return m.ensureBuiltinPipeline(ctx, pipelineStore, pipeline)
}

// isBuiltinPipelineType 是否为内置流水线类型（精确匹配共享类型，或触发专用前缀匹配）
func (m *PipelineManager) isBuiltinPipelineType(pipelineType string) bool {
	_, ok := ResolveBuiltinTemplateType(pipelineType)
	return ok
}

// shouldUpdateBuiltinPipelineFromTemplate 判断内置流水线是否需要根据模板更新
// 空版本或非法 currentVersion 都视为需要更新，允许从模板自愈到合法版本；
// 非法 templateVersion 由调用方处理，避免纯判断函数产生日志等副作用
func shouldUpdateBuiltinPipelineFromTemplate(currentVersion, templateVersion string) (bool, error) {
	current, err := semver.StrictNewVersion(currentVersion)
	if err != nil {
		return true, nil // nolint: nilerr
	}
	target, err := semver.StrictNewVersion(templateVersion)
	if err != nil {
		return false, err
	}
	return current.LessThan(target), nil
}

// ensureBuiltinPipeline 确保工作空间级共享内置流水线（dockerfile / helm-git-build）
// 的已应用模板版本及构建机调度段与当前状态一致；任一不一致时重写调度段整份更新蓝盾并回写本地
func (m *PipelineManager) ensureBuiltinPipeline(
	ctx context.Context,
	pipelineStore *PipelineStore,
	pipeline *Pipeline,
) (*Pipeline, error) {
	tmpl, err := m.getPipelineTemplateByPipelineType(ctx, pipeline.Type)
	if err != nil {
		return nil, errors.Wrapf(err, "load template for workspace %s pipeline %s", m.workspaceID, pipeline.Type)
	}
	agentHashID, err := NewBuildNodeManager(m.db, m.workspaceID).getBoundAgentHashID(ctx)
	if err != nil {
		return nil, errors.Wrapf(err, "ensure builtin pipeline %s of workspace %s", pipeline.Type, m.workspaceID)
	}

	needsUpdate, err := m.needsBuiltinPipelineSync(ctx, pipeline, tmpl, agentHashID)
	if err != nil {
		return nil, errors.Wrapf(err, "check builtin pipeline %s sync of workspace %s", pipeline.Type, m.workspaceID)
	}
	if !needsUpdate {
		return pipeline, nil
	}

	client, err := bkci.New(m.callerOf(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "create bkci client")
	}
	return m.updateBuiltinPipeline(ctx, client, pipelineStore, pipeline, tmpl, agentHashID)
}

// needsBuiltinPipelineSync 判断共享内置流水线是否需要重新下发
// 模板版本升高、已应用构建机变化，或官方基础镜像源 host 与已应用值不一致时返回 true
func (m *PipelineManager) needsBuiltinPipelineSync(
	ctx context.Context,
	pipeline *Pipeline,
	tmpl *PipelineTemplate,
	agentHashID string,
) (bool, error) {
	agentMismatch := pipeline.AppliedBuildAgentHashID != agentHashID
	registryMismatch := pipeline.AppliedBaseImageRegistryHost != tmpl.BaseImageRegistryHost
	versionOutdated, err := shouldUpdateBuiltinPipelineFromTemplate(pipeline.TemplateVersion, tmpl.Version)
	if err != nil {
		// 不允许因模板版本异常而继续使用旧构建机或旧镜像源
		if agentMismatch || registryMismatch {
			return false, errors.Wrapf(
				err, "workspace %s pipeline %s has invalid template version %q",
				m.workspaceID, pipeline.Type, tmpl.Version,
			)
		}
		log.Warnf(ctx, "invalid bkci pipeline template version %q: %v", tmpl.Version, err)
		return false, nil
	}
	return versionOutdated || agentMismatch || registryMismatch, nil
}

// SyncBuildAgent 将工作空间下所有已应用构建机与当前绑定不一致的内置流水线同步到蓝盾
//
// 读写模型：读取 BuildNodeBinding、Pipeline、PipelineTemplate，更新 Pipeline
// 行为约定：
//  1. 现查最新构建机绑定，跳过自定义流水线及构建机已一致的流水线（不借机触发纯模板升版）
//  2. 单条失败不中断其余流水线；远端已删除（404）打告警跳过，其余错误汇总返回交由任务重试
func (m *PipelineManager) SyncBuildAgent(ctx context.Context) error {
	agentHashID, err := NewBuildNodeManager(m.db, m.workspaceID).getBoundAgentHashID(ctx)
	if err != nil {
		return errors.Wrapf(err, "sync build agent of workspace %s", m.workspaceID)
	}

	pipelineStore := store.Of(m.db, PipelineMeta)
	pipelines, err := pipelineStore.List(ctx, ByWorkspace(m.workspaceID))
	if err != nil {
		return errors.Wrapf(err, "list pipelines of workspace %s", m.workspaceID)
	}

	triggerMgr := newTriggerPipelineManager(m.db, m.workspaceID)
	tmplCache := make(map[PipelineType]*PipelineTemplate)
	var (
		client bkci.Client
		errs   []error
	)

	loadTemplate := func(tmplType PipelineType) (*PipelineTemplate, error) {
		if cached, ok := tmplCache[tmplType]; ok {
			return cached, nil
		}
		loaded, tmplErr := m.getPipelineTemplate(ctx, string(tmplType))
		if tmplErr != nil {
			return nil, tmplErr
		}
		tmplCache[tmplType] = loaded
		return loaded, nil
	}

	for i := range pipelines {
		p := &pipelines[i]
		tmplType, isBuiltin := ResolveBuiltinTemplateType(p.Type)
		if !isBuiltin || p.AppliedBuildAgentHashID == agentHashID {
			continue
		}

		tmpl, tmplErr := loadTemplate(tmplType)
		if tmplErr != nil {
			errs = append(errs, errors.Wrapf(tmplErr, "pipeline %s (%s)", p.Type, p.ID))
			continue
		}

		if client == nil {
			c, cErr := bkci.New(auth.MustGetUser(ctx))
			if cErr != nil {
				errs = append(errs, errors.Wrap(cErr, "create bkci client"))
				break
			}
			client = c
		}

		if syncErr := m.syncBuiltinPipeline(
			ctx, client, triggerMgr, pipelineStore, p, tmpl, agentHashID,
		); syncErr != nil {
			errs = append(errs, syncErr)
		}
	}

	if len(errs) > 0 {
		return errors.Wrapf(
			stderrors.Join(errs...),
			"sync %d builtin pipeline(s) of workspace %s",
			len(errs), m.workspaceID,
		)
	}
	return nil
}

// syncBuiltinPipeline 将单条内置流水线同步到目标构建机；远端已删除（404）时打告警跳过
func (m *PipelineManager) syncBuiltinPipeline(
	ctx context.Context,
	client bkci.Client,
	triggerMgr *TriggerPipelineManager,
	pipelineStore *PipelineStore,
	pipeline *Pipeline,
	tmpl *PipelineTemplate,
	agentHashID string,
) error {
	var syncErr error
	if appID, isTrigger := ParseBuildTriggerPipelineType(pipeline.Type); isTrigger {
		_, syncErr = triggerMgr.syncExistingWithClient(
			ctx, client, pipelineStore, pipeline, tmpl, appID, agentHashID,
		)
	} else {
		_, syncErr = m.updateBuiltinPipeline(ctx, client, pipelineStore, pipeline, tmpl, agentHashID)
	}
	if syncErr == nil {
		return nil
	}

	// 远端流水线已被人为删除时重试无法恢复，在此吞掉错误并打告警，不阻塞其余流水线
	if errors.Is(syncErr, bkci.ObjectNotFound) {
		log.Warnf(
			ctx,
			"skip syncing workspace %s pipeline %s (%s): remote pipeline not found in bkci",
			m.workspaceID, pipeline.Type, pipeline.ID,
		)
		return nil
	}

	return errors.Wrapf(syncErr, "pipeline %s (%s)", pipeline.Type, pipeline.ID)
}

// createPipeline 创建或校验蓝盾流水线并写入本地数据库
func (m *PipelineManager) createPipeline(ctx context.Context, pipelineType string) (*Pipeline, error) {
	var (
		pipelineID    string
		tmplVersion   string
		agentHashID   string
		baseImageHost string
	)

	isBuiltin := m.isBuiltinPipelineType(pipelineType)
	// 内置流水线先读取工作空间构建机绑定；读取失败直接终止，避免回退到公共构建机
	if isBuiltin {
		var err error
		if agentHashID, err = NewBuildNodeManager(m.db, m.workspaceID).getBoundAgentHashID(ctx); err != nil {
			return nil, errors.Wrapf(err, "create builtin pipeline %s of workspace %s", pipelineType, m.workspaceID)
		}
	}

	project, err := store.Of(m.db, ProjectMeta).Get(ctx, ByWorkspace(m.workspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "get project by workspace %s", m.workspaceID)
	}

	client, err := bkci.New(m.callerOf(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "create bkci client")
	}

	// 内置流水线在蓝盾上不存在，按模板与当前构建机绑定创建；自定义流水线的 ID 即 Type，不在蓝盾新建
	if isBuiltin {
		tmpl, tmplErr := m.getPipelineTemplateByPipelineType(ctx, pipelineType)
		if tmplErr != nil {
			return nil, errors.Wrapf(tmplErr, "get pipeline template with type: %s", pipelineType)
		}
		stages, stageErr := applyAgentDispatchToStages(tmpl.Stages, agentHashID)
		if stageErr != nil {
			return nil, errors.Wrapf(stageErr, "apply build agent dispatch to pipeline %s stages", pipelineType)
		}

		// 新空间先登记凭证，避免创建出引用不存在凭证的流水线
		if err = m.ensureBaseImageCredential(ctx, client, tmpl, project.Code, ""); err != nil {
			return nil, errors.Wrapf(err, "prepare pipeline %s for workspace %s", pipelineType, m.workspaceID)
		}

		baseImageHost = tmpl.BaseImageRegistryHost
		pipelineID, err = client.CreatePipeline(ctx, project.Code, tmpl.Name, tmpl.Description, stages)
		if err != nil {
			return nil, errors.Wrapf(err, "create bkci pipeline with type: %s", pipelineType)
		}
		tmplVersion = tmpl.Version
	} else {
		pipelineID = pipelineType
	}

	// 调用 bkci API 获取流水线信息，确保流水线确实存在
	bkciPipeline, err := client.GetPipeline(ctx, project.Code, pipelineID)
	if err != nil {
		return nil, errors.Wrapf(err, "get bkci pipeline %s to verify existence", pipelineID)
	}

	pipeline := &Pipeline{
		ID:                           pipelineID,
		Type:                         pipelineType,
		WorkspaceID:                  m.workspaceID,
		ProjectCode:                  project.Code,
		Name:                         bkciPipeline.Name,
		Description:                  bkciPipeline.Description,
		TemplateVersion:              tmplVersion,
		AppliedBuildAgentHashID:      agentHashID,
		AppliedBaseImageRegistryHost: baseImageHost,
		Creator:                      auth.MustGetUser(ctx).ID,
	}

	if err = store.Of(m.db, PipelineMeta).Create(ctx, pipeline); err != nil {
		return nil, errors.Wrap(err, "insert pipeline to db")
	}

	return pipeline, nil
}

// getPipelineTemplateByPipelineType 按流水线实例 type 解析模板类型后加载模板
// 触发专用复合 type（build-trigger-{appID}）会解析为模板类型 build-trigger
func (m *PipelineManager) getPipelineTemplateByPipelineType(
	ctx context.Context, pipelineType string,
) (*PipelineTemplate, error) {
	templateType, ok := ResolveBuiltinTemplateType(pipelineType)
	if !ok {
		return nil, errors.Errorf("pipeline type %s is not a builtin template type", pipelineType)
	}
	return m.getPipelineTemplate(ctx, string(templateType))
}

// getPipelineTemplate 根据模板类型从模板存储中获取对应的流水线模板
func (m *PipelineManager) getPipelineTemplate(ctx context.Context, templateType string) (*PipelineTemplate, error) {
	tmpl, err := store.Of(m.db, PipelineTemplateMeta).Get(ctx, ByType(templateType))
	if err != nil {
		return nil, errors.Wrapf(err, "get pipeline template by type %s", templateType)
	}
	return tmpl, nil
}

// updateBuiltinPipeline 下发共享内置流水线，成功后再回写模板版本、构建机及官方源
func (m *PipelineManager) updateBuiltinPipeline(
	ctx context.Context,
	client bkci.Client,
	pipelineStore *PipelineStore,
	pipeline *Pipeline,
	tmpl *PipelineTemplate,
	agentHashID string,
) (*Pipeline, error) {
	stages, err := applyAgentDispatchToStages(tmpl.Stages, agentHashID)
	if err != nil {
		return nil, errors.Wrapf(err, "apply build agent dispatch to pipeline %s stages", pipeline.Type)
	}

	// 存量空间在首次构建或构建机同步时补齐凭证，失败后下次可重试
	if err = m.ensureBaseImageCredential(
		ctx, client, tmpl, pipeline.ProjectCode, pipeline.AppliedBaseImageRegistryHost,
	); err != nil {
		return nil, errors.Wrapf(err, "prepare pipeline %s for workspace %s", pipeline.ID, m.workspaceID)
	}

	if err = client.UpdatePipeline(
		ctx, pipeline.ProjectCode, pipeline.ID, tmpl.Name, tmpl.Description, stages,
	); err != nil {
		return nil, errors.Wrapf(
			err, "update workspace %s builtin pipeline %s in project %s (template %s -> %s, agent %q -> %q)",
			m.workspaceID, pipeline.Type, pipeline.ProjectCode,
			pipeline.TemplateVersion, tmpl.Version, pipeline.AppliedBuildAgentHashID, agentHashID,
		)
	}

	pipeline.Name = tmpl.Name
	pipeline.Description = tmpl.Description
	pipeline.TemplateVersion = tmpl.Version
	pipeline.AppliedBuildAgentHashID = agentHashID
	pipeline.AppliedBaseImageRegistryHost = tmpl.BaseImageRegistryHost
	if err = pipelineStore.Update(
		ctx,
		pipeline,
		store.UpdateSelected(
			"name", "description", "templateVersion",
			"appliedBuildAgentHashID", "appliedBaseImageRegistryHost",
		),
		ByWorkspaceAndType(m.workspaceID, pipeline.Type),
	); err != nil {
		return nil, errors.Wrapf(err, "update builtin pipeline %s of workspace %s", pipeline.Type, m.workspaceID)
	}
	return pipeline, nil
}
