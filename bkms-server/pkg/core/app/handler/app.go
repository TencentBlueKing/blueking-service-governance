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

// Package handler contains Gin handlers for app APIs.
package handler

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/martinlindhe/base36"
	"github.com/mitchellh/mapstructure"
	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	appcfgapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	coderepoapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/apierrs"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/customrole"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	helmdeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/helm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/overview"
	deploystatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/status"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/hostport"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/component"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/rainbowtconf"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/helm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	alertstrategy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor/alert/strategy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor/usergroup"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/lifecycle"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/customruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/promotion"
	workloadruntime "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/runtime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// Handler handles Gin app API requests.
type Handler struct {
	registry   *storereg.Registry
	persistMgr *customruntime.PersistManager
}

// New creates a Handler.
func New(registry *storereg.Registry) *Handler {
	snapshotService := snapshot.NewService(registry.DB)
	return &Handler{
		registry:   registry,
		persistMgr: customruntime.NewPersistManager(registry.DB, snapshotService),
	}
}

func (h *Handler) apps() *bkmsapp.ApplicationStore {
	return store.Of(h.registry.DB, bkmsapp.AppMeta)
}

// CreateApp 创建应用。
//
//	@ID				CreateApp
//	@Summary		创建应用
//	@Description	type 为 trpc/taf 时已废弃，内部兼容创建为 bkmsApp，请改用 POST /workspaces/{workspaceID}/bkmsapps
//	@Tags			app
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string						true	"工作空间 ID"
//	@Param			body		body		serializer.CreateAppInput	true	"创建应用请求"
//	@Success		200			{object}	serializer.CreateAppOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/apps [post]
func (h *Handler) CreateApp(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var input serializer.CreateAppInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 旧 trpc / taf 创建入口软过渡：在 checkAppCreatable 之前进入废弃观测，确保重名/鉴权失败也能记录观测并下发 Deprecation 头；
	// 内部翻译为 bkmsApp 参数并通过 lifecycle.Create 落库，不再产生任何旧 type=trpc/taf 数据；
	// helm / agones 仍为当前有效路径，不触发废弃观测。
	if input.Type == bkmsapp.AppTypeTRPC || input.Type == bkmsapp.AppTypeTAF { //nolint:staticcheck // 旧接口兼容入口
		h.createLegacyAppModelAsBKMSApp(c, uriInput.WorkspaceID, &input)
		return
	}

	ctx := c.Request.Context()
	if err := h.checkAppCreatable(ctx, uriInput.WorkspaceID, input.Name); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 构建 Application 模型
	app := &bkmsapp.Application{
		ID:          input.ID,
		WorkspaceID: uriInput.WorkspaceID,
		Name:        input.Name,
		Type:        input.Type,
		DisplayName: input.Name,
		Creator:     auth.MustGetUser(ctx).ID,
		CreatedAt:   time.Now(),
	}

	// 设置类型特定字段
	var err error
	if appruntime.IsHelmBasedType(input.Type) {
		if len(input.HelmSpec.HelmSource.ValueFiles) == 0 {
			input.HelmSpec.HelmSource.ValueFiles = []string{"values.yaml"}
		}
		helmSpec := new(bkmsapp.HelmSpec)
		if err = mapstructure.Decode(input.HelmSpec, helmSpec); err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "decode helm spec"))
			return
		}
		if err = resolveHelmGitRepo(helmSpec.HelmSource); err != nil {
			bkerrs.AbortWithErr(c, err)
			return
		}
		if helmSpec.HelmSource != nil && helmSpec.HelmSource.HelmRepoConfig != nil {
			if err = helm.ValidateRepoURL(helmSpec.HelmSource.HelmRepoConfig.RepoURL); err != nil {
				bkerrs.AbortInvalidArg(c, err, i18n.Msg("helm repository address is not allowed"))
				return
			}
			if err = helmSpec.HelmSource.HelmRepoConfig.SetUserPass(
				nil,
				input.HelmSpec.HelmSource.HelmRepoConfig.Username,
				input.HelmSpec.HelmSource.HelmRepoConfig.Password,
			); err != nil {
				bkerrs.AbortInvalidArg(c, err, i18n.Msg("invalid Helm repository credentials"))
				return
			}
		}
		app.HelmSpec = helmSpec
	}

	buildConfig, err := h.createBuildConfig(ctx, app, input.BuildConfig)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 根据应用类型创建特定资源（复用现有逻辑）
	if err = h.createAppByType(ctx, app, &input); err != nil {
		bkerrs.AbortWithErr(c, err, appcfgapierrs.InvalidConfigSpec)
		return
	}

	h.onAppCreated(ctx, app, buildConfig)

	ginutils.OK(c, serializer.CreateAppOutput{
		Data: new(serializer.AppOutputObj).FromModel(app),
	})
}

// createLegacyAppModelAsBKMSApp 将旧 POST /apps 的 trpc / taf 请求软过渡为 bkmsApp 落库。
func (h *Handler) createLegacyAppModelAsBKMSApp(
	c *gin.Context,
	workspaceID string,
	input *serializer.CreateAppInput,
) {
	ginutils.MarkDeprecatedRouteVariant(c, input.Type)

	ctx := c.Request.Context()
	if err := h.checkAppCreatable(ctx, workspaceID, input.Name); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	var framework, language string
	var params *lifecycle.CreateParams
	switch input.Type {
	case bkmsapp.AppTypeTRPC: //nolint:staticcheck // 旧接口兼容入口
		framework = appruntime.FrameworkTRPC
		if input.AppModelSpec != nil && input.AppModelSpec.TrpcSpec != nil {
			language = input.AppModelSpec.TrpcSpec.Language
		}
		if input.AppModelSpec != nil {
			params = input.AppModelSpec.ToTrpcLifecycleCreateParams()
		}
	case bkmsapp.AppTypeTAF: //nolint:staticcheck // 旧接口兼容入口
		framework = appruntime.FrameworkTAF
		language = appruntime.LanguageCpp
		if input.AppModelSpec != nil {
			params = input.AppModelSpec.ToTafLifecycleCreateParams()
		}
	}
	if params == nil {
		params = &lifecycle.CreateParams{FrameworkConfig: map[string]any{}}
	}

	app := &bkmsapp.Application{
		ID:          input.ID,
		WorkspaceID: workspaceID,
		Name:        input.Name,
		Type:        bkmsapp.AppTypeBKMSApp,
		Framework:   framework,
		Language:    language,
		DisplayName: input.Name,
		Creator:     auth.MustGetUser(ctx).ID,
		CreatedAt:   time.Now(),
	}
	h.createBKMSApp(c, app, params, input.BuildConfig)
}

// checkAppCreatable 校验工作空间与创建权限，并确认同名应用不存在。
func (h *Handler) checkAppCreatable(ctx context.Context, workspaceID, name string) error {
	// 先校验 workspace 存在，再校验创建应用权限，保证错误语义与其他 workspace 级接口一致。
	if _, err := ginperm.ValidateWorkspaceForAppCreate(ctx, h.registry, workspaceID); err != nil {
		return err
	}

	// 检查应用是否已存在
	existingApp, err := h.apps().Get(ctx, bkmsapp.ByName(workspaceID, name))
	if existingApp != nil {
		return bkerrs.Errorf(bkerrs.ErrCodeInvalidRequest, i18n.Msg("app %s already exists"), name)
	}
	if err != nil && !errors.Is(err, bkmsapp.ErrAppNotFound) {
		return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "check app existence")
	}
	return nil
}

// createBuildConfig 校验并写入应用的构建配置，同时确保构建与 Helm 源使用的蓝盾代码库已关联到工作空间。
func (h *Handler) createBuildConfig(
	ctx context.Context,
	app *bkmsapp.Application,
	input *serializer.BuildConfigInput,
) (*imagebuild.AppBuildConfig, error) {
	buildConfig, err := input.ToModel(app.ID)
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInvalidRequest, i18n.Msg("invalid build configuration"))
	}
	imageReferenceValidator := workloadruntime.NewImageReferenceValidator(h.registry.DB)
	if err = build.ValidatePlatformBuildImages(
		ctx, imageReferenceValidator, h.persistMgr, mods.Of(app).PlatformBuild, buildConfig, app.WorkspaceID,
	); err != nil {
		// 镜像源鉴权失败或不可达时改镜像引用也没用，按内部错误上报；其余按参数问题。
		if build.IsImageRegistryFailure(err) {
			return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "validate platform build images")
		}
		return nil, bkerrs.Wrap(
			err,
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("invalid platform build image configuration"),
		)
	}
	if err = coderepo.SaveAll(
		ctx, h.registry.DB, collectRepositoriesForCreateApp(app.WorkspaceID, app.Type, app.HelmSpec, buildConfig),
	); err != nil {
		return nil, bkerrs.Match(errors.Wrap(err, "save workspace repositories"), coderepoapierrs.Rules)
	}
	if err = imagebuild.CreateAppBuildConfig(ctx, h.registry.DB, buildConfig, auth.MustGetUser(ctx).ID); err != nil {
		return nil, errors.Wrap(err, "create build config")
	}
	return buildConfig, nil
}

// onAppCreated 应用创建成功后异步初始化镜像、默认告警策略与操作审计
func (h *Handler) onAppCreated(ctx context.Context, app *bkmsapp.Application, buildConfig *imagebuild.AppBuildConfig) {
	// 创建成功后再拉镜像数据。仓库暂时不可用不回滚应用，用户可稍后在制品管理同步
	go func() {
		rCtx := context.WithoutCancel(ctx)
		// 选择镜像仓库时没有构建完成事件，这里刷新一次 Tag，部署页才能选到已有镜像
		if appruntime.IsAppModelType(app.Type) && buildConfig.SourceType == imagebuild.SourceTypeImageRegistry {
			if _, err := snapshot.NewService(h.registry.DB).RefreshAppSnapshots(rCtx, app.ID); err != nil {
				log.Errorf(rCtx, "refresh initial image snapshots for app %s failed: %v", app.ID, err)
			}
			return
		}

		// 平台构建使用的自定义镜像还需登记为工作空间候选项
		if persistErr := h.persistMgr.PersistAfterSave(rCtx, app.WorkspaceID, buildConfig); persistErr != nil {
			log.Errorf(rCtx, "persist custom runtime images for workspace %s failed: %v", app.WorkspaceID, persistErr)
		}
	}()

	// 创建应用后，异步为该应用初始化默认监控告警策略，应用部署后真正下发到监控平台
	go func() {
		bgCtx := context.WithoutCancel(ctx)
		ws, wsErr := store.Of(h.registry.DB, workspace.Meta).Get(bgCtx, workspace.ByWorkspaceID(app.WorkspaceID))
		if wsErr != nil {
			log.Errorf(bgCtx, "get workspace %s for default alert strategies failed: %v", app.WorkspaceID, wsErr)
			return
		}
		noticeGroupIDs, groupErr := usergroup.ResolveDefaultAlertNoticeGroupIDs(
			bgCtx,
			ws,
			usergroup.New(),
			perm.NewManager(),
			auth.MustGetUser(ctx).ID,
		)
		if groupErr != nil {
			log.Errorf(
				bgCtx,
				"resolve default alert user group for workspace %s failed: %v",
				app.WorkspaceID,
				groupErr,
			)
			return
		}
		initErr := alertstrategy.NewService(storereg.G().DB).InitDefaultAlertStrategiesForApp(
			bgCtx, app.WorkspaceID, app.ID, app.Name, auth.MustGetUser(ctx).ID, noticeGroupIDs,
		)
		if initErr != nil {
			// 初始化失败不影响应用创建结果，仅记录错误日志，由后续重试/手动补偿处理。
			log.Errorf(bgCtx, "init default alert strategies for app %s failed: %v", app.ID, initErr)
		}
	}()

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeCreate,
		audit.ResourceTypeApp,
		app.ID,
		audit.WithDataAfter(app),
		audit.WithWorkspaceID(app.WorkspaceID),
		audit.WithAppID(app.ID),
	)
}

// GetAppIDAutoSuffix 获取创建应用时使用的自动 ID 后缀。
//
//	@ID			GetAppIDAutoSuffix
//	@Summary	获取创建应用时使用的自动 ID 后缀
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Success	200	{object}	serializer.GetAppIDAutoSuffixOutput
//	@Router		/apps/auto-id-suffix [get]
func (h *Handler) GetAppIDAutoSuffix(c *gin.Context) {
	suffix := newAppIDSuffix()
	ginutils.OK(c, serializer.GetAppIDAutoSuffixOutput{Suffix: suffix})
}

// newAppIDSuffix 生成用于拼接应用 ID 的后缀字符串，通常来说是一个格式为 "-xxxxxx" 的字符串。
// 注意：该函数并不保证应用使用该后缀生成的应用 ID 绝对不重复（当前使用随机数），调用方需要处理
// 可能的重复情况。
//
// - return: "-12ac55", nil
//
// 后缀去除 "-" 后，长度不超过 6 个字符，可能包含数字和小写字母。
func newAppIDSuffix() string {
	// AppID 自动后缀采用长度为 6 字符的 base36 编码，其中 zzzzzz 对应的十进制数是 2176782335，
	// 生成 [1, 2176782335] 范围的随机数。
	val := rand.IntN(2_176_782_335) + 1              // nolint: gosec
	s := strings.ToLower(base36.Encode(uint64(val))) // nolint
	return "-" + s
}

// ResolveApp 通过 ID 或 Name 解析应用，返回应用 ID 和 Name。
//
//	@ID			ResolveApp
//	@Summary	通过 ID 或 Name 解析应用
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Param		app			path		string	true	"应用 ID 或名称"
//	@Success	200			{object}	serializer.ResolveAppOutput
//	@Failure	404			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/apps/resolve/{app} [get]
func (h *Handler) ResolveApp(c *gin.Context) {
	var uriInput serializer.ResolveAppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	input := uriInput.App

	app, err := h.apps().Get(ctx, bkmsapp.ByID(input))
	if err != nil && !errors.Is(err, bkmsapp.ErrAppNotFound) {
		bkerrs.AbortInternal(c, errors.Wrap(err, "resolve app by ID"))
		return
	}
	if app == nil {
		app, err = h.apps().Get(ctx, bkmsapp.ByName(uriInput.WorkspaceID, input))
		if err != nil {
			if errors.Is(err, bkmsapp.ErrAppNotFound) {
				bkerrs.AbortWithErr(c, bkerrs.Errorf(
					bkerrs.ErrCodeNotFound,
					i18n.Msg("app %s not found"),
					input,
				))
				return
			}
			bkerrs.AbortInternal(c, errors.Wrap(err, "resolve app by name"))
			return
		}
	}

	if _, err = ginperm.ValidateAppByID(ctx, h.registry, app.ID, ginperm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ginutils.OK(c, serializer.ResolveAppOutput{
		Data: &serializer.ResolveAppOutputObj{
			ID:   app.ID,
			Name: app.Name,
		},
	})
}

// GetApp 查询单个应用详情。
//
//	@ID			GetApp
//	@Summary	查询单个应用详情
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string	true	"应用 ID"
//	@Success	200		{object}	serializer.GetAppOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID} [get]
func (h *Handler) GetApp(c *gin.Context) {
	var uriInput serializer.AppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	buildConfig, err := imagebuild.GetAppBuildConfig(ctx, h.registry.DB, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get build config"))
		return
	}

	var appModel *appmodel.AppModel
	var components []serializer.ComponentOutputObj
	if appruntime.IsAppModelType(app.Type) {
		appModel, err = store.Of(h.registry.DB, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(app.ID))
		if err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "get app model"))
			return
		}

		// NOTE: 对于引用了空间组件的应用组件，后端在实现上仅存储了引用关系。
		// 为了前端能够显示引用组件的相关信息，需要额外处理将空间组件的信息填入应用组件后再返回
		components, err = h.convertAppComponentsForOutput(ctx, app.WorkspaceID, appModel.Components)
		if err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "convert components"))
			return
		}
	}

	frameworkSpec, err := h.frameworkSpecView(ctx, app)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "load framework config file"))
		return
	}
	outputObj := new(serializer.AppDetailOutputObj).FromModel(
		app, buildConfig, appModel, components, frameworkSpec,
	)
	outputObj.Type = compatAppTypeForRequest(c.Request, app)
	ginutils.OK(c, serializer.GetAppOutput{Data: outputObj})
}

// frameworkSpecView 为应用详情构造旧 trpcSpec / tafSpec 字段的兼容视图。
// 字段来自应用栈和唯一 framework def 及其默认文件内容；非 tRPC/TAF 应用、无唯一 def 或缺少默认文件实例时
// 保持已有字段并留空缺失部分，不让详情接口失败。
//
// Deprecated: bkmsApp 迁移兼容，所有客户端改读 framework、language 与框架配置 def 后删除。
func (h *Handler) frameworkSpecView(
	ctx context.Context,
	app *bkmsapp.Application,
) (serializer.FrameworkSpecView, error) {
	if !appruntime.IsAppModelType(app.Type) {
		return serializer.FrameworkSpecView{}, nil
	}
	stack := mods.Of(app).Stack
	if stack.Framework != appruntime.FrameworkTRPC && stack.Framework != appruntime.FrameworkTAF {
		return serializer.FrameworkSpecView{}, nil
	}
	view := serializer.FrameworkSpecView{
		Framework: stack.Framework,
		Language:  stack.Language,
	}

	// 优先直接查询框架可挂载文件（其 Name/MountDir 同样取自 def），避免正常路径重复查询一次 framework def。
	file, err := appcfg.NewMountableFileProvider(h.registry.DB).GetFrameworkMountableFile(ctx, app.ID, "")
	if err == nil {
		view.FileName = file.Name
		view.FilePath = file.MountDir
		view.FileContent = file.Content
		return view, nil
	}
	if errors.Is(err, appcfg.ErrMultipleFrameworkConfigFiles) {
		return view, nil
	}
	if !errors.Is(err, appcfg.ErrNoConfigFileFound) {
		return serializer.FrameworkSpecView{}, errors.Wrapf(err, "load framework config content for app %s", app.ID)
	}

	// 若存量数据仅有唯一 framework def 而缺少 __default__ 实例，回退读取 def 保留文件名与挂载目录，不让 GetApp 报错。
	defs, err := appcfg.ListDefsByApp(
		ctx,
		store.Of(h.registry.DB, appcfg.AppConfigFileDefMeta),
		app.ID,
		appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework),
	)
	if err != nil {
		return serializer.FrameworkSpecView{}, errors.Wrapf(err, "list framework defs for app %s", app.ID)
	}
	if len(defs) != 1 {
		return view, nil
	}
	view.FileName = defs[0].Name
	view.FilePath = defs[0].MountDir
	return view, nil
}

// ListApps 查询 app 列表，只返回基本信息。
//
//	@ID			ListApps
//	@Summary	查询 app 列表
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Param		appName		query		string	false	"应用名过滤"
//	@Success	200			{object}	serializer.ListAppsOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/apps [get]
func (h *Handler) ListApps(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var queryInput serializer.ListAppsQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	opts := []store.Opt{bkmsapp.InWorkspace(uriInput.WorkspaceID)}
	if queryInput.AppName != "" {
		opts = append(opts, store.Where("name", queryInput.AppName))
	}
	listed, err := h.apps().List(ctx, opts...)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list apps"))
		return
	}
	apps := lo.ToSlicePtr(listed)

	if len(apps) == 0 {
		// 没有 app 时及时返回, 避免空请求权限管理器
		ginutils.OK(c, serializer.ListAppsOutput{Data: []*serializer.AppInfoOutputObj{}})
		return
	}

	appIDs := make([]string, 0, len(apps))
	for _, app := range apps {
		appIDs = append(appIDs, app.ID)
	}

	hasPermApps, err := perm.NewManager().FilterViewableApps(ctx, uriInput.WorkspaceID, appIDs)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "filter apps permission"))
		return
	}

	filteredApps := lo.Filter(apps, func(app *bkmsapp.Application, _ int) bool {
		return hasPermApps.Has(app.ID)
	})
	if len(filteredApps) == 0 {
		ginutils.OK(c, serializer.ListAppsOutput{Data: []*serializer.AppInfoOutputObj{}})
		return
	}

	filteredAppIDs := lo.Map(filteredApps, func(app *bkmsapp.Application, _ int) string { return app.ID })
	latestOperations, err := audit.GetLatestSuccessfulOperationsByApps(
		ctx, h.registry.DB, uriInput.WorkspaceID, filteredAppIDs,
	)
	if err != nil {
		log.Warnf(ctx, "list apps: %v", err)
		latestOperations = nil
	}

	deployStatusMap, err := h.listViewableDeployStatuses(ctx, uriInput.WorkspaceID, filteredApps)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	legacyCLI := isLegacyAppTypeCLI(c.Request)
	output := make([]*serializer.AppInfoOutputObj, 0, len(filteredApps))
	for _, app := range filteredApps {
		latestOperation := latestOperations[app.ID]
		item := new(serializer.AppInfoOutputObj).FromModel(
			app, deployStatusMap[app.ID], latestOperation.CreatedAt, latestOperation.Username,
		)
		if legacyCLI {
			item.Type = legacyCompatAppType(app)
		}
		output = append(output, item)
	}

	ginutils.OK(c, serializer.ListAppsOutput{Data: output})
}

// listViewableDeployStatuses 查询应用在各环境下的部署状态，只保留当前用户可在部署管理中查看的环境
func (h *Handler) listViewableDeployStatuses(
	ctx context.Context, workspaceID string, apps []*bkmsapp.Application,
) (map[string][]deploystatus.AppDeployStatus, error) {
	statuses, err := deploystatus.NewDeployStatusService(h.registry.DB).ListForAppsInWorkspace(ctx, workspaceID, apps)
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "list apps deploy statuses")
	}
	return ginperm.FilterAppDeployStatuses(ctx, h.registry, workspaceID, statuses)
}

// DeleteApp 删除单个应用。
//
//	@ID			DeleteApp
//	@Summary	删除单个应用
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID			path		string	true	"应用 ID"
//	@Success	200				{object}	serializer.EmptyOutput
//	@Failure	400				{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID} 	[delete]
func (h *Handler) DeleteApp(c *gin.Context) {
	var uriInput serializer.AppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeDelete)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	operator := auth.MustGetUser(ctx).ID

	// 检查是否存在活跃的部署
	if err = h.ensureNoActiveDeployments(ctx, app); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 从自定义角色的指定应用中去掉该应用，避免之后新建同 ID 的应用继承旧授权
	if err = customrole.PruneApp(ctx, h.registry.DB, perm.NewManager(), app.WorkspaceID, app.ID); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "prune app from custom roles"))
		return
	}

	// 清理应用关联资源
	if err = h.cleanupAppResources(ctx, app.ID); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "cleanup app resources"))
		return
	}
	// 根据应用类型删除特定资源
	if appruntime.IsAppModelType(app.Type) {
		if err = h.deleteAppModelApp(ctx, app); err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "delete appmodel app resources"))
			return
		}
	} else if appruntime.IsHelmBasedType(app.Type) {
		if err = h.deleteHelmApp(ctx, app); err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "delete helm app resources"))
			return
		}
	}

	// 删除应用基础数据
	if err = h.apps().DeleteIfExists(ctx, bkmsapp.ByName(app.WorkspaceID, app.Name)); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "delete app"))
		return
	}
	h.cleanupAlertStrategiesAsync(ctx, app, operator)

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeDelete,
		audit.ResourceTypeApp,
		app.ID,
		audit.WithDataBefore(app),
		audit.WithWorkspaceID(app.WorkspaceID),
		audit.WithAppID(app.ID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

func (h *Handler) ensureNoActiveDeployments(ctx context.Context, app *bkmsapp.Application) error {
	var (
		hasActive bool
		err       error
	)
	switch {
	case appruntime.IsAppModelType(app.Type):
		hasActive, err = appmodeldeploy.HasActiveDeployments(ctx, h.registry.DB, app.ID)
	case appruntime.IsHelmBasedType(app.Type):
		hasActive, err = helmdeploy.HasActiveDeployments(ctx, h.registry.DB, app.ID)
	default:
		return nil
	}
	if err != nil {
		return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "check active deployments")
	}
	if hasActive {
		return bkerrs.New(
			bkerrs.ErrCodeInvalidRequest, i18n.Msg("app has active deployments, please remove them first"),
		)
	}
	return nil
}

// UpdateAppDisplayName 更新应用显示名称。
//
//	@ID			UpdateAppDisplayName
//	@Summary	更新应用显示名称
//	@Tags		app
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string								true	"应用 ID"
//	@Param		body	body		serializer.UpdateAppDisplayNameInput	true	"更新显示名请求"
//	@Success	200		{object}	serializer.EmptyOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/display-name [put]
func (h *Handler) UpdateAppDisplayName(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var input serializer.UpdateAppDisplayNameInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = h.apps().Update(ctx, map[string]any{"displayName": input.DisplayName}, bkmsapp.ByID(app.ID)); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "update app display name"))
		return
	}

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeUpdate,
		audit.ResourceTypeApp,
		app.ID,
		audit.WithAttribute(audit.AttributeDisplayName),
		audit.WithDataBefore(app.DisplayName),
		audit.WithDataAfter(input.DisplayName),
		audit.WithWorkspaceID(app.WorkspaceID),
		audit.WithAppID(app.ID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// UpdateAppVisibleEnvs 更新应用可见标准环境名单。
//
//	@ID			UpdateAppVisibleEnvs
//	@Summary	更新应用可见环境名单
//	@Tags		app
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string								true	"应用 ID"
//	@Param		body	body		serializer.UpdateAppVisibleEnvsInput	true	"更新可见环境请求"
//	@Success	200		{object}	serializer.EmptyOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Failure	403		{object}	bkerrs.GinErrorOutput
//	@Failure	404		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/visible-envs [put]
func (h *Handler) UpdateAppVisibleEnvs(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var input serializer.UpdateAppVisibleEnvsInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	envs, err := store.Of(h.registry.DB, envmodel.EnvMeta).
		List(ctx, envmodel.InWorkspace(app.WorkspaceID), envmodel.AvailableToApp(app.ID), envmodel.NewestFirst())
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list app environments"))
		return
	}
	names := *input.VisibleEnvNames
	if err = validateVisibleEnvs(app.ID, names, envs); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = h.apps().Update(ctx, map[string]any{"visibleEnvNames": names}, bkmsapp.ByID(app.ID)); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "update app visible envs"))
		return
	}

	// 添加操作审计：可见环境名单直接决定应用能部署到哪些标准环境，变更需可追溯
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeUpdate,
		audit.ResourceTypeApp,
		app.ID,
		audit.WithAttribute(audit.AttributeVisibleEnvNames),
		audit.WithDataBefore(app.VisibleEnvNames),
		audit.WithDataAfter(names),
		audit.WithWorkspaceID(app.WorkspaceID),
		audit.WithAppID(app.ID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// validateVisibleEnvs 校验可见名单；envs 为工作空间的标准环境及当前应用的特性环境。
func validateVisibleEnvs(appID string, names []string, envs []envmodel.Environment) error {
	// 空名单表示全部可见，不会隐藏任何环境。
	if len(names) == 0 {
		return nil
	}
	// 提交的名单只能包含存在的标准环境。
	envByName := lo.SliceToMap(envs, func(env envmodel.Environment) (string, envmodel.Environment) {
		return env.Name, env
	})
	var missingNames, featureNames []string
	for _, name := range names {
		env, exists := envByName[name]
		if !exists {
			missingNames = append(missingNames, name)
		} else if env.IsFeatureEnv() {
			featureNames = append(featureNames, name)
		}
	}
	if len(missingNames) > 0 {
		return bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("visible environments do not exist: %s"),
			strings.Join(missingNames, ", "),
		)
	}
	if len(featureNames) > 0 {
		return bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("feature environments cannot be set as visible environments: %s"),
			strings.Join(featureNames, ", "),
		)
	}

	// 未选中的标准环境不能已有部署，也不能是特性环境的父环境。
	for _, env := range envs {
		if env.IsFeatureEnv() || lo.Contains(names, env.Name) {
			continue
		}
		// AppIDs 在尝试部署时加入，卸载成功后移除，覆盖部署中、失败和成功。
		if lo.Contains(env.AppIDs, appID) {
			return bkerrs.Errorf(
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("environment %q has a deployment and must remain visible"),
				env.Name,
			)
		}
		if lo.ContainsBy(envs, func(featureEnv envmodel.Environment) bool {
			return featureEnv.IsFeatureEnv() && featureEnv.SourceEnvID == env.ID
		}) {
			return bkerrs.Errorf(
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("environment %q is the parent of a feature environment and must remain visible"),
				env.Name,
			)
		}
	}
	return nil
}

// GetAppDeployStatuses 查询应用在各环境及各泳道上的部署状态，只包含当前用户可在部署管理中查看的环境。
//
//	@ID			GetAppDeployStatuses
//	@Summary	查询应用在各环境及各泳道上的部署状态
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string	true	"应用 ID"
//	@Success	200		{object}	serializer.GetAppDeployStatusesOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/deploy-statuses [get]
func (h *Handler) GetAppDeployStatuses(c *gin.Context) {
	var uriInput serializer.AppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	deployStatusMap, err := h.listViewableDeployStatuses(ctx, app.WorkspaceID, []*bkmsapp.Application{app})
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ginutils.OK(c, serializer.GetAppDeployStatusesOutput{
		Data: lo.Map(
			deployStatusMap[app.ID],
			func(row deploystatus.AppDeployStatus, _ int) *serializer.AppDeployedEnvOutputObj {
				return new(serializer.AppDeployedEnvOutputObj).FromModel(row)
			},
		),
	})
}

// GetAppDeployOverview 查询 trpc/taf 应用在已关联环境上的部署总览，只包含当前用户可在部署管理中查看的环境。
//
//	@ID			GetAppDeployOverview
//	@Summary	查询应用在各环境上的部署总览（仅 trpc/taf）
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string	true	"应用 ID"
//	@Success	200		{object}	serializer.GetAppDeployOverviewOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/deploy-overview [get]
func (h *Handler) GetAppDeployOverview(c *gin.Context) {
	var uriInput serializer.AppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if !appruntime.IsAppModelType(app.Type) {
		bkerrs.AbortWithErr(c, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("deploy overview is only supported for tRPC and TAF apps, got type %q"),
			app.Type,
		))
		return
	}

	svc := overview.NewService(h.registry.DB)
	result, err := svc.GetOverview(ctx, app,
		func(ctx context.Context, envs []envmodel.Environment) ([]envmodel.Environment, error) {
			return ginperm.FilterAppEnvs(ctx, h.registry, app, envs, ginperm.TypeViewInEnv)
		},
	)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "build app deploy overview"))
		return
	}

	ginutils.OK(c, new(serializer.GetAppDeployOverviewOutput).FromModel(result))
}

// createAppByType 根据应用类型创建特定资源（仅 Helm / Agones 走此路径，trpc / taf 已软过渡至 lifecycle）
func (h *Handler) createAppByType(
	ctx context.Context,
	app *bkmsapp.Application,
	_ *serializer.CreateAppInput,
) error {
	switch app.Type {
	// Helm，Agones 底层实现都是基于 Helm Chart
	case bkmsapp.AppTypeHelm, bkmsapp.AppTypeAgones:
		if err := h.createHelmApp(ctx, app); err != nil {
			return errors.Wrap(err, "create helm app resources")
		}
	default:
		return bkerrs.Errorf(bkerrs.ErrCodeInvalidRequest, i18n.Msg("unsupported app type %s"), app.Type)
	}
	return nil
}

// deleteAppModelApp 删除 AppModel 类型应用资源
// 由于不同 workloadType 的删除流程一致，因此不需要根据 workloadType 分发
func (h *Handler) deleteAppModelApp(ctx context.Context, app *bkmsapp.Application) error {
	// 1. 删除 AppModel
	if err := appmodel.DeleteAppModel(ctx, h.registry.DB, app.ID); err != nil {
		return errors.Wrapf(err, "delete app(%s) model", app.Name)
	}

	// 2. 删除所有关联的配置文件、def 及版本记录
	if _, err := store.Of(h.registry.DB, appcfg.AppConfigFileMeta).
		DeleteMany(ctx, appcfg.FilesByApp(app.ID)); err != nil {
		return errors.Wrapf(err, "delete app(%s) config files", app.Name)
	}
	if _, err := store.Of(h.registry.DB, appcfg.AppConfigFileDefMeta).DeleteMany(
		ctx, appcfg.DefsByApp(app.ID),
	); err != nil {
		return errors.Wrapf(err, "delete app(%s) config file defs", app.Name)
	}
	if _, err := store.Of(h.registry.DB, appcfg.AppConfigFileVersionMeta).DeleteMany(
		ctx, appcfg.VersionsByApp(app.ID),
	); err != nil {
		return errors.Wrapf(err, "delete app(%s) config file versions", app.Name)
	}

	// 3. 删除北极星配置
	if _, err := store.Of(h.registry.DB, polaris.ConfigMeta).DeleteMany(ctx, polaris.ByApp(app.ID)); err != nil {
		return errors.Wrapf(err, "delete app(%s) polaris configs", app.Name)
	}

	// 4. 删除 HostPort 配置
	if err := store.Of(h.registry.DB, hostport.HostPortConfigMeta).DeleteIfExists(
		ctx, hostport.ByApp(app.ID),
	); err != nil {
		return errors.Wrapf(err, "delete app(%s) hostport config", app.Name)
	}

	// 删除应用规格配置
	if _, err := store.Of(h.registry.DB, appspec.AppSpecMeta).DeleteMany(ctx, appspec.ByApp(app.ID)); err != nil {
		return errors.Wrap(err, "delete app specs")
	}

	return nil
}

// cleanupAppResources 清理应用关联的所有资源
// 注意：此函数不删除应用本身，仅清理关联资源
func (h *Handler) cleanupAppResources(ctx context.Context, appID string) error {
	// TODO 确认是否需要删除蓝盾侧数据
	// 删除构建配置
	if err := imagebuild.DeleteAppBuildConfigs(ctx, h.registry.DB, appID); err != nil {
		return errors.Wrap(err, "delete build configs")
	}

	// 删除镜像晋级记录
	if _, err := store.Of(h.registry.DB, promotion.Meta).DeleteMany(ctx, promotion.ByApp(appID)); err != nil {
		return errors.Wrap(err, "delete promotions")
	}

	// 删除七彩石入口
	if err := rainbowtconf.DeleteByApp(ctx, h.registry.DB, appID); err != nil {
		return errors.Wrap(err, "delete rainbow tconf entry")
	}

	return nil
}

// cleanupAlertStrategiesAsync 异步清理已删除应用关联的全部告警策略。
func (h *Handler) cleanupAlertStrategiesAsync(
	ctx context.Context,
	app *bkmsapp.Application,
	operator string,
) {
	go func() {
		bgCtx := context.WithoutCancel(ctx)
		ws, err := store.Of(h.registry.DB, workspace.Meta).Get(bgCtx, workspace.ByWorkspaceID(app.WorkspaceID))
		if err != nil {
			log.Errorf(bgCtx, "get workspace %s for app %s alert cleanup failed: %v", app.WorkspaceID, app.ID, err)
			return
		}

		err = alertstrategy.NewService(h.registry.DB).DeleteByApp(bgCtx, ws, app.WorkspaceID, app.ID, operator)
		if err != nil {
			log.Errorf(bgCtx, "cleanup alert strategies for deleted app %s failed: %v", app.ID, err)
		}
	}()
}

func (h *Handler) convertAppComponentsForOutput(
	ctx context.Context,
	workspaceID string,
	appComponents []*component.Component,
) ([]serializer.ComponentOutputObj, error) {
	var workspaceComponentsMap map[string]*workspace.Component
	if hasWorkspaceComponentRef(appComponents) {
		workspaceComponents, err := store.Of(h.registry.DB, workspace.ComponentMeta).
			List(ctx, workspace.ComponentsIn(workspaceID))
		if err != nil {
			return nil, err
		}
		workspaceComponentsMap = make(map[string]*workspace.Component, len(workspaceComponents))
		for _, workspaceComp := range lo.ToSlicePtr(workspaceComponents) {
			workspaceComponentsMap[workspaceComp.Name] = workspaceComp
		}
	}

	output := make([]serializer.ComponentOutputObj, 0, len(appComponents))
	for _, appComponent := range appComponents {
		output = append(output, convertAppComponentForOutput(ctx, appComponent, workspaceComponentsMap))
	}
	return output, nil
}

func hasWorkspaceComponentRef(appComponents []*component.Component) bool {
	for _, appComponent := range appComponents {
		if appComponent != nil && appComponent.RefWorkspaceCompName != "" {
			return true
		}
	}
	return false
}

func convertAppComponentForOutput(
	ctx context.Context,
	appComponent *component.Component,
	workspaceComponentsMap map[string]*workspace.Component,
) serializer.ComponentOutputObj {
	if appComponent == nil {
		return serializer.ComponentOutputObj{}
	}
	if appComponent.RefWorkspaceCompName != "" {
		// convert referenced component for output
		workspaceComponent, ok := workspaceComponentsMap[appComponent.RefWorkspaceCompName]
		if !ok {
			// 通常情况下应该存在对应的空间组件，这里为了避免异常情况下影响接口返回，增加托底逻辑
			log.Warnf(ctx, "workspace component %s not found", appComponent.RefWorkspaceCompName)
			workspaceComponent = &workspace.Component{}
		}

		return serializer.ComponentOutputObj{
			Name:                 appComponent.Name,
			RefWorkspaceCompName: appComponent.RefWorkspaceCompName,
			Type:                 workspaceComponent.Type,
			Version:              workspaceComponent.Version,
			Properties:           workspaceComponent.Properties,
			ScopeType:            string(workspaceComponent.ScopeType),
			ScopeEnvNames:        workspaceComponent.ScopeEnvNames,
		}
	}
	// convert instantiated component for output
	return serializer.ComponentOutputObj{
		Name:       appComponent.Name,
		Type:       appComponent.Type,
		Version:    appComponent.Version,
		Properties: appComponent.Properties,
		// 组件实例默认全局生效
		ScopeType: string(component.ScopeTypeGlobal),
	}
}
