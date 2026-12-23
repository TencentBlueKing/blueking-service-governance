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

package snapshot

import (
	"context"
	"strings"
	"time"

	"github.com/TencentBlueKing/gopkg/collection/set"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	build "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/baseregistry"
	bkmsreg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/registry"
)

// 快照陈旧阈值
const (
	// staleTTLDisabled 关闭按时间过期刷新：已有快照即使很久没更新也不刷，只在条数为 0 时初始化
	staleTTLDisabled time.Duration = 0
	// customImageStaleTTL 工作空间自定义镜像超过此时长未刷新则视为过期，查询时顺带异步补刷
	customImageStaleTTL = 5 * time.Minute
)

// ErrRepoNotFound 远端镜像仓库为空或不存在。
// mirrors 等制品库在仓库内镜像全部删除（或从未推送）时，tags/list 返回 NAME_UNKNOWN 而不是空列表，两种情况无法区分
var ErrRepoNotFound = errors.New("image repository is empty or not found")

// ErrRepoAuthRequired 镜像仓库拒绝了列出 Tag 的请求，需检查仓库凭证和拉取权限
var ErrRepoAuthRequired = errors.New("image repository authentication required")

// Service 镜像快照服务
type Service struct {
	db *mongo.Database
}

// NewService 创建 Service 实例
func NewService(db *mongo.Database) *Service {
	return &Service{db: db}
}

// RepoKeyInfo 仓库 key 解析结果
type RepoKeyInfo struct {
	RepoKey  string
	RepoName string
	Username string
	Password string
}

// ResolveRepoKeyForRepository 为平台运行时镜像统一解析快照查询、刷新和标签校验使用的仓库实例
func (s *Service) ResolveRepoKeyForRepository(repoName string) (*RepoKeyInfo, error) {
	repoName = strings.TrimSpace(repoName)
	if repoName == "" {
		return nil, errors.New("repository name is required")
	}

	// 仅显式指向官方源的镜像使用平台凭据，未配置或其他源仍按匿名仓库查询
	info := &RepoKeyInfo{RepoName: repoName}
	if official, ok := loadOfficialBaseImageRegistry(); ok && official.ContainsRepo(repoName) {
		info.Username, info.Password = official.Username, official.Password
	}

	info.RepoKey = GenerateRepoKey(repoName, info.Username, info.Password)
	return info, nil
}

// loadOfficialBaseImageRegistry 从当前进程配置构造官方基础镜像仓库；配置未加载时返回 false
func loadOfficialBaseImageRegistry() (baseregistry.Registry, bool) {
	if config.G == nil {
		return baseregistry.Registry{}, false
	}

	cfg := config.G.ImageBuild.BaseImageRegistry
	return baseregistry.Registry{
		Host:     cfg.Host,
		Username: cfg.Username,
		Password: cfg.Password,
	}, true
}

// ResolveRepoKeyForApp 解析应用的仓库信息，返回 repoKey、repoName 和认证信息
func (s *Service) ResolveRepoKeyForApp(
	ctx context.Context, appID string,
) (*RepoKeyInfo, error) {
	app, err := store.Of(s.db, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(appID))
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s", appID)
	}

	cfg, err := build.GetAppBuildConfig(ctx, s.db, app.ID)
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build config", app.ID)
	}

	return s.ResolveRepoKeyFromConfig(ctx, cfg, app)
}

// ResolveRepoKeyFromConfig 根据指定的构建配置计算快照键，用于比较变更前后的镜像仓库
func (s *Service) ResolveRepoKeyFromConfig(
	ctx context.Context, cfg *build.AppBuildConfig, app *bkmsapp.Application,
) (*RepoKeyInfo, error) {
	info, err := build.ResolveImageRepoInfo(ctx, s.db, cfg, app.WorkspaceID, app.Name)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve image repository for app %s", app.ID)
	}

	// 只在访问镜像仓库时解析当前空间凭证，不改变部署使用的应用配置和拉取配置哈希。
	if cfg != nil && cfg.Image != nil && cfg.Image.UseWorkspaceCredential {
		reg, err := workspace.GetWorkspaceImageRegistry(ctx, s.db, app.WorkspaceID)
		if err != nil && !errors.Is(err, bkmsreg.ErrImageRegistryNotFound) {
			return nil, errors.Wrapf(err, "get image registry for workspace %s", app.WorkspaceID)
		}

		// 空间未配置仓库或目标不属于当前空间时，仍可匿名同步公开镜像。
		if reg != nil && reg.ContainsImage(info.RepoName) {
			info.Username, info.Password = reg.Username, reg.Password
		}
	}

	return &RepoKeyInfo{
		RepoKey:  GenerateRepoKey(info.RepoName, info.Username, info.Password),
		RepoName: info.RepoName,
		Username: info.Username,
		Password: info.Password,
	}, nil
}

// ResolveRepoKeyForWorkspace 解析工作空间自定义镜像的仓库信息，返回 repoKey、repoName 和认证信息。
//
// 自定义镜像必须按 workspaceID 反查 image_registries 获取当前生效的镜像源账密，不使用平台基础镜像配置
//
// 契约约束：涉及自定义镜像的下游实现一律通过本方法取 repoKey，不得各自直接调用
// GenerateRepoKey，否则同一镜像会算出不同的 repoKey 导致快照对不上。
func (s *Service) ResolveRepoKeyForWorkspace(
	ctx context.Context, workspaceID, imageName string,
) (*RepoKeyInfo, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	imageName = strings.TrimSpace(imageName)
	if workspaceID == "" {
		return nil, errors.New("workspaceID is required")
	}
	if imageName == "" {
		return nil, errors.New("image name is required")
	}

	reg, err := workspace.GetWorkspaceImageRegistry(ctx, s.db, workspaceID)
	if err != nil {
		return nil, errors.Wrap(err, "get workspace image registry")
	}

	return &RepoKeyInfo{
		RepoKey:  GenerateRepoKey(imageName, reg.Username, reg.Password),
		RepoName: imageName,
		Username: reg.Username,
		Password: reg.Password,
	}, nil
}

// RefreshWorkspaceSnapshots 按工作空间凭证刷新自定义镜像快照
func (s *Service) RefreshWorkspaceSnapshots(
	ctx context.Context, workspaceID, imageName string,
) (*RefreshResult, error) {
	info, err := s.ResolveRepoKeyForWorkspace(ctx, workspaceID, imageName)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve repo key for workspace %s image %s", workspaceID, imageName)
	}
	return s.refreshSnapshotsByRepoInfo(ctx, info)
}

// GetWorkspaceSnapshotStatus 按工作空间凭证口径查自定义镜像的快照状态。
//
// repoKey 必须经 ResolveRepoKeyForWorkspace 计算，才能与刷新流程写入的状态对上；
// 该镜像尚无任何快照记录时返回 nil，调用方据此判断是否需要初始化刷新
func (s *Service) GetWorkspaceSnapshotStatus(
	ctx context.Context, workspaceID, imageName string,
) (*RepoSnapshotStatus, error) {
	info, err := s.ResolveRepoKeyForWorkspace(ctx, workspaceID, imageName)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve repo key for workspace %s image %s", workspaceID, imageName)
	}

	return GetRepoStatus(ctx, s.db, info.RepoKey)
}

// ListRepositoryTags 从本地 Image 查询指定镜像仓库的标签名和 RepoSnapshotStatus
//
// 如果本地还没有该仓库的快照记录，会复用刷新流程异步触发一次初始化同步；
// 本次请求仍返回当前本地结果，避免前端接口被远端镜像仓库请求阻塞。
func (s *Service) ListRepositoryTags(
	ctx context.Context, info *RepoKeyInfo, keyword string,
) ([]string, *RepoSnapshotStatus, error) {
	// 下推关键字匹配，只读排序需要的 Tag 名称，详情由调用方按页回查
	tags, err := listTags(ctx, s.db, InRepo(info.RepoKey), store.ContainsIgnoreCase(keyword, "tag"))
	if err != nil {
		return nil, nil, errors.Wrapf(err, "list tag names for %s", info.RepoName)
	}

	// 官方镜像不启用 TTL 懒刷新，其快照陈旧属存量问题，另行评估
	status, err := GetRepoStatus(ctx, s.db, info.RepoKey)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "get snapshot status for %s", info.RepoName)
	}

	// 关键字未命中不能当作仓库尚未初始化
	if s.shouldTriggerRefresh(int64(len(tags)), status, keyword, staleTTLDisabled) {
		s.triggerRefreshAsync(ctx, info)
	}

	return tags, status, nil
}

// ListAppSnapshots 从本地快照查询镜像列表，conds 用于追加过滤条件（如按构建配置筛选）。
func (s *Service) ListAppSnapshots(
	ctx context.Context,
	appID, keyword string,
	page, pageSize int,
	conds ...store.Opt,
) ([]Image, int64, *RepoSnapshotStatus, error) {
	info, err := s.ResolveRepoKeyForApp(ctx, appID)
	if err != nil {
		return nil, 0, nil, errors.Wrapf(err, "resolve repo key for app %s", appID)
	}

	// 应用产物镜像已有构建成功等 4 个事件驱动的刷新触发点，不需要 TTL 懒刷新
	return s.listSnapshotsByRepoInfo(ctx, info, keyword, page, pageSize, staleTTLDisabled, conds...)
}

// ListWorkspaceSnapshots 从本地快照查询工作空间自定义镜像的标签列表。
//
// 与官方镜像、应用产物镜像不同，本路径启用 TTL 懒刷新：快照超过 customImageStaleTTL
// 未成功刷新时异步补一次，本次请求仍立即返回当前快照内容
func (s *Service) ListWorkspaceSnapshots(
	ctx context.Context,
	workspaceID, imageName, keyword string,
	page, pageSize int,
) ([]Image, int64, *RepoSnapshotStatus, error) {
	info, err := s.ResolveRepoKeyForWorkspace(ctx, workspaceID, imageName)
	if err != nil {
		return nil, 0, nil, errors.Wrapf(err, "resolve repo key for workspace %s image %s", workspaceID, imageName)
	}

	return s.listSnapshotsByRepoInfo(ctx, info, keyword, page, pageSize, customImageStaleTTL)
}

// ListWorkspaceSnapshotsByRepoInfo 在 repoKey 已解析好时读自定义镜像快照，启用 TTL 懒刷新
func (s *Service) ListWorkspaceSnapshotsByRepoInfo(
	ctx context.Context, info *RepoKeyInfo, keyword string, page, pageSize int,
) ([]Image, int64, *RepoSnapshotStatus, error) {
	return s.listSnapshotsByRepoInfo(ctx, info, keyword, page, pageSize, customImageStaleTTL)
}

// RefreshSnapshotsByRepoInfo 在 repoKey 已解析好时同步刷新快照
func (s *Service) RefreshSnapshotsByRepoInfo(ctx context.Context, info *RepoKeyInfo) (*RefreshResult, error) {
	return s.refreshSnapshotsByRepoInfo(ctx, info)
}

// listSnapshotsByRepoInfo 从本地快照查询仓库实例的标签列表。
//
// staleTTL 控制是否启用 TTL 懒刷新，传 staleTTLDisabled 则只保留「快照为空则初始化」的原有行为
func (s *Service) listSnapshotsByRepoInfo(
	ctx context.Context,
	info *RepoKeyInfo,
	keyword string,
	page, pageSize int,
	staleTTL time.Duration,
	conds ...store.Opt,
) ([]Image, int64, *RepoSnapshotStatus, error) {
	// 查询快照
	snapshots, err := ListImagePage(ctx, s.db, info.RepoKey, keyword, page, pageSize, conds...)
	if err != nil {
		return nil, 0, nil, errors.Wrapf(err, "list snapshot page for %s", info.RepoName)
	}

	// 获取仓库状态
	status, err := GetRepoStatus(ctx, s.db, info.RepoKey)
	if err != nil {
		return nil, 0, nil, errors.Wrapf(err, "get snapshot status for %s", info.RepoName)
	}

	// 刷新只能异步：本次请求必须立即返回当前快照，不被远端镜像仓库请求阻塞
	// 带过滤条件时 total==0 仅代表当前筛选无命中，不能误判为仓库未初始化
	if len(conds) == 0 && s.shouldTriggerRefresh(snapshots.Total, status, keyword, staleTTL) {
		s.triggerRefreshAsync(ctx, info)
	}

	return snapshots.Items, snapshots.Total, status, nil
}

func (s *Service) triggerRefreshAsync(ctx context.Context, info *RepoKeyInfo) {
	// 保留请求身份，查询返回后刷新仍需完成；并发请求由刷新状态互斥
	log.Infof(ctx, "snapshot of %s is empty or stale, triggering refresh", info.RepoName)
	go func() {
		refreshCtx := context.WithoutCancel(ctx)
		if _, err := s.refreshSnapshotsByRepoInfo(refreshCtx, info); err != nil {
			log.Errorf(refreshCtx, "trigger refresh for %s failed: %v", info.RepoName, err)
		}
	}()
}

// shouldTriggerRefresh 判断查询标签列表时是否顺带触发一次异步刷新
func (s *Service) shouldTriggerRefresh(
	total int64, status *RepoSnapshotStatus, keyword string, staleTTL time.Duration,
) bool {
	// 已在刷新中再起 goroutine 也只会撞上 TrySetRefreshing，直接跳过
	if status != nil && status.RefreshStatus == RefreshStatusRefreshing {
		return false
	}
	// 未过滤时 total==0 才是从未初始化；带关键字的 0 只说明当前搜索没命中
	if total == 0 && strings.TrimSpace(keyword) == "" {
		return true
	}
	// 存量路径传 staleTTLDisabled，不做陈旧判断
	if staleTTL <= staleTTLDisabled {
		return false
	}
	// 状态记录缺失或从未成功刷新过，都视为已过期，否则这批快照将永远不会被刷新
	if status == nil || status.LastRefreshedAt == nil {
		return true
	}
	return time.Since(*status.LastRefreshedAt) > staleTTL
}

// RefreshAppSnapshots 刷新应用镜像快照。
//
// forceDetailSyncTags 中的标签会无条件重新拉取详情，即使本地快照已有详情；
// 不传该参数时，默认同步详情尚未补全（builtAt 为空）、被标记需重拉，以及 latest 的标签
func (s *Service) RefreshAppSnapshots(
	ctx context.Context, appID string, forceDetailSyncTags ...string,
) (*RefreshResult, error) {
	info, err := s.ResolveRepoKeyForApp(ctx, appID)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve repo key for app %s", appID)
	}
	return s.refreshSnapshotsByRepoInfo(ctx, info, forceDetailSyncTags...)
}

// RefreshRepositorySnapshots 按与快照查询相同的认证信息主动刷新平台运行时镜像
func (s *Service) RefreshRepositorySnapshots(ctx context.Context, repoName string) (*RefreshResult, error) {
	info, err := s.ResolveRepoKeyForRepository(repoName)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve repo key for repository %s", repoName)
	}
	return s.refreshSnapshotsByRepoInfo(ctx, info)
}

func (s *Service) refreshSnapshotsByRepoInfo(
	ctx context.Context, info *RepoKeyInfo, forceDetailSyncTags ...string,
) (*RefreshResult, error) {
	// 先落库标记，确保即使抢不到刷新权，这些标签也会在后续任意一次刷新中被重新拉取详情
	if len(forceDetailSyncTags) > 0 {
		if err := MarkDetailSyncPending(ctx, s.db, info.RepoKey, forceDetailSyncTags); err != nil {
			return nil, errors.Wrapf(err, "mark detail sync pending for %s", info.RepoKey)
		}
	}

	// 常规刷新沿用远端仓库不存在时清理快照的规则
	return s.RefreshSnapshotsWithTagLoader(ctx, s.listRemoteTags, info)
}

// RefreshSnapshotsWithTagLoader 取得刷新权后加载一次远端全集，统一更新 Image、TagSuppression 和 RepoSnapshotStatus
// 加载失败时不执行差异更新；调用方负责决定空仓库是有效结果还是错误
func (s *Service) RefreshSnapshotsWithTagLoader(
	ctx context.Context, loadTags func(context.Context, *RepoKeyInfo) ([]string, error), info *RepoKeyInfo,
) (*RefreshResult, error) {
	// 已取消的请求不发起刷新；一旦开始写入刷新状态，必须等到数据库确认是否取得刷新权
	if err := ctx.Err(); err != nil {
		return nil, errors.Wrapf(err, "start snapshot refresh for %s", info.RepoKey)
	}

	// 幂等性检查：未取得刷新权时不调用加载器，也不改写快照
	persistCtx := context.WithoutCancel(ctx)
	acquired, err := TrySetRefreshing(persistCtx, s.db, info.RepoKey)
	if err != nil {
		return nil, errors.Wrapf(err, "acquire refresh for %s", info.RepoKey)
	}

	if !acquired {
		log.Infof(ctx, "snapshot refresh for %s is already in progress", info.RepoKey)
		return &RefreshResult{
			Status:  RefreshResultRefreshing,
			Message: "Snapshot refresh for this repository is already in progress",
		}, nil
	}

	// 远端请求仍遵守原请求的取消和超时，失败时走统一的状态回置
	var result *RefreshResult
	remoteTags, err := loadTags(ctx, info)
	if err == nil {
		// 远端已返回，后续落库不得再受请求取消影响，否则 tag 已拉到却写不进状态
		result, err = s.applyRemoteTags(persistCtx, info, remoteTags)
	}

	if err != nil {
		// 回置要用未取消的 ctx：失败常源于 ctx 超时，复用同一个 ctx 会连状态也写不进去，
		// 而 TrySetRefreshing 无超时恢复，状态将永久停在 refreshing 挡死后续所有刷新
		if statusErr := UpsertRepoStatus(persistCtx, s.db, &RepoSnapshotStatus{
			RepoKey:       info.RepoKey,
			RepoName:      info.RepoName,
			RefreshStatus: RefreshStatusIdle,
			LastError:     err.Error(),
		}); statusErr != nil {
			log.Errorf(persistCtx, "record refresh failure status for %s failed: %v", info.RepoKey, statusErr)
		}

		return nil, errors.Wrapf(err, "refresh snapshots for %s", info.RepoKey)
	}

	return result, nil
}

func (s *Service) listRemoteTags(ctx context.Context, info *RepoKeyInfo) ([]string, error) {
	// 获取远程所有标签
	client := registry.New(info.Username, info.Password, true)
	remoteTags, err := client.ListAllTags(ctx, info.RepoName)
	if err == nil {
		return remoteTags, nil
	}

	if registry.IsRepoNotFound(err) {
		return nil, s.clearMissingRepo(ctx, info, err)
	}

	// 只在请求镜像仓库时识别鉴权失败，避免把数据库等内部错误当作仓库凭证问题
	if registry.IsAuthRequired(err) {
		return nil, errors.Wrapf(ErrRepoAuthRequired, "list all tags for %s: %v", info.RepoName, err)
	}

	return nil, errors.Wrapf(err, "list all tags for %s", info.RepoName)
}

// applyRemoteTags 执行标签刷新核心逻辑，按远端全集更新 Image 与 TagSuppression
func (s *Service) applyRemoteTags(
	persistCtx context.Context, info *RepoKeyInfo, remoteTags []string,
) (*RefreshResult, error) {
	// 获取本地已有标签
	localTags, err := ListAllTags(persistCtx, s.db, info.RepoKey)
	if err != nil {
		return nil, errors.Wrapf(err, "list local tags for %s", info.RepoKey)
	}

	// 已标记删除的标签不能仅凭远端列表恢复
	suppressedTags, err := ListSuppressedTags(persistCtx, s.db, info.RepoKey)
	if err != nil {
		return nil, errors.Wrapf(err, "list suppressed tags for %s", info.RepoKey)
	}

	localTagSet := set.NewStringSetWithValues(localTags)
	remoteTagSet := set.NewStringSetWithValues(remoteTags)
	suppressedTagSet := set.NewStringSetWithValues(suppressedTags)

	// tags/list 残留的已删除 tag 命中 suppression，不写回，交给详情同步复核。
	// 复核不看本地快照是否存在：删除流程写入 suppression 后删快照失败，会留下两者并存，只有复核能清掉
	recheckTags, unsuppressedTags := lo.FilterReject(remoteTags, func(tag string, _ int) bool {
		return suppressedTagSet.Has(tag)
	})

	newTags := lo.Filter(unsuppressedTags, func(tag string, _ int) bool {
		return !localTagSet.Has(tag)
	})

	// 只有远端名单已不再返回的 suppression 才能清理。「本地快照仍在」不能作为依据：
	// 删除流程先写 suppression 再删快照，与刷新并发时这正是删除中的正常中间状态；
	// manifest 重新存在时由详情同步的复核负责删除 suppression。
	staleSuppressions := lo.Filter(suppressedTags, func(tag string, _ int) bool {
		return !remoteTagSet.Has(tag)
	})

	if err = DeleteTagSuppressions(persistCtx, s.db, info.RepoKey, staleSuppressions); err != nil {
		return nil, errors.Wrapf(err, "delete stale suppressions for %s", info.RepoKey)
	}

	// 只对新增标签进行插入
	if len(newTags) > 0 {
		if err = UpsertTags(persistCtx, s.db, info.RepoKey, newTags); err != nil {
			return nil, errors.Wrap(err, "upsert new snapshots")
		}
	}

	// 删除远程已消失的标签
	removedCount, err := DeleteTagsNotIn(persistCtx, s.db, info.RepoKey, remoteTags)
	if err != nil {
		return nil, errors.Wrapf(err, "delete snapshots absent from remote tags for %s", info.RepoKey)
	}

	// 标签变更已持久化，再释放刷新权并调度详情同步
	message, err := s.finishRefresh(persistCtx, info, recheckTags)
	if err != nil {
		return nil, errors.Wrapf(err, "finish snapshot refresh for %s", info.RepoKey)
	}

	return &RefreshResult{
		Status:        RefreshResultSuccess,
		Message:       message,
		AddedTagCnt:   int64(len(newTags)),
		RemovedTagCnt: removedCount,
	}, nil
}

// finishRefresh 更新 RepoSnapshotStatus，并为详情缺失的 Image 和待复核的 TagSuppression 提交任务
func (s *Service) finishRefresh(persistCtx context.Context, info *RepoKeyInfo, recheckTags []string) (string, error) {
	// 更新状态为 idle + lastRefreshedAt（必须在提交异步任务之前，确保状态已重置为 idle，
	// 否则异步任务消费时 TrySetDetailSyncing 会因状态非 idle 而失败）
	refreshAt := time.Now()
	if err := UpsertRepoStatus(persistCtx, s.db, &RepoSnapshotStatus{
		RepoKey:         info.RepoKey,
		RepoName:        info.RepoName,
		RefreshStatus:   RefreshStatusIdle,
		LastRefreshedAt: &refreshAt,
		LastError:       "",
	}); err != nil {
		return "", errors.Wrapf(err, "update status after refresh for %s", info.RepoKey)
	}

	// 状态重置为 idle 后，判断是否需要异步触发详情同步
	unsyncedDetailTags, err := ListUnsyncedDetailTags(persistCtx, s.db, info.RepoKey)
	if err != nil {
		return "", errors.Wrapf(err, "list unsynced detail tags for %s", info.RepoKey)
	}

	if len(unsyncedDetailTags) == 0 && len(recheckTags) == 0 {
		return "Snapshot refresh completed, no tags need detail sync", nil
	}

	// 通过任务队列异步触发详情同步（构造时即完成凭据加密）
	detailSyncArgs, err := NewImageDetailSyncArgs(info.RepoKey, info.RepoName, info.Username, info.Password)
	if err != nil {
		log.Errorf(persistCtx, "encrypt credentials for detail sync task %s failed: %v", info.RepoKey, err)
		return "Snapshot refresh completed, but the detail sync task was not submitted", nil
	}

	// 详情任务入队失败必须对调用方可见
	detailSyncArgs.SuppressedTags = recheckTags
	if err := taskq.Enqueue(persistCtx, DetailSyncTask.NewTask(*detailSyncArgs)); err != nil {
		return "", errors.Wrapf(err, "enqueue image detail sync task for %s", info.RepoKey)
	}

	return "Snapshot refresh completed, and the detail sync task has started asynchronously", nil
}

// clearMissingRepo 远端仓库为空或不存在时清空本地快照，再返回 ErrRepoNotFound。
//
// suppression 必须保留：NAME_UNKNOWN 也可能来自仓库改名、无权限或制品库短暂异常，
// 仓库恢复后 tags/list 残留的已删除 tag 仍要靠它拦住；快照是可重建的缓存，清掉无妨
func (s *Service) clearMissingRepo(ctx context.Context, info *RepoKeyInfo, listErr error) error {
	ctx = context.WithoutCancel(ctx)
	removedCount, err := DeleteTagsNotIn(ctx, s.db, info.RepoKey, nil)
	if err != nil {
		return errors.Wrapf(err, "clear local snapshots for missing repo %s", info.RepoKey)
	}
	log.Infof(ctx, "repository %s is empty or not found, removed %d local snapshots", info.RepoName, removedCount)
	return errors.Wrapf(ErrRepoNotFound, "list all tags for %s: %v", info.RepoName, listErr)
}
