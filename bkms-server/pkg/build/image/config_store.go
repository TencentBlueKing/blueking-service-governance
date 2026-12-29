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

package build

import (
	"context"
	"slices"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var (
	// ErrMultipleConfigsUnsupported 只有代码仓库来源支持多份构建配置
	ErrMultipleConfigsUnsupported = errors.New("only code repository sources support multiple build configs")
	// ErrDefaultConfigUndeletable 默认构建配置不能删除
	ErrDefaultConfigUndeletable = errors.New("default build config cannot be deleted")
	// ErrConfigAlreadyDefault 构建配置已经是默认配置
	ErrConfigAlreadyDefault = errors.New("build config is already the default")
	// ErrSourceTypeMismatch 构建配置与应用当前的来源类型不一致
	ErrSourceTypeMismatch = errors.New("build config does not match the build source type")
	// ErrBuildSourceConflict 预检查后构建来源或待更新的配置发生变化。
	ErrBuildSourceConflict = errors.New("build source or configuration changed concurrently")
)

// GetBuildSource 读取应用的构建来源，不存在返回 ErrConfigNotFound
func GetBuildSource(ctx context.Context, db *mongo.Database, appID string) (*BuildSource, error) {
	src, err := store.Of(db, BuildSourceMeta).Get(ctx, ByApp(appID))
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build source", appID)
	}
	return src, nil
}

// ListAppBuildConfigs 列出未删除的构建配置：默认在前，其余按创建时间升序
func ListAppBuildConfigs(ctx context.Context, db *mongo.Database, appID string) ([]*AppBuildConfig, error) {
	src, err := GetBuildSource(ctx, db, appID)
	if err != nil {
		return nil, err
	}
	cfgs, err := store.Of(db, BuildConfigMeta).List(ctx, ByApp(appID), notDeleted(), store.Asc("createdAt"))
	if err != nil {
		return nil, errors.Wrapf(err, "list app %s build configs", appID)
	}
	result := lo.Map(cfgs, func(cfg BuildConfig, _ int) *AppBuildConfig { return newAppBuildConfig(src, &cfg) })
	slices.SortStableFunc(result, func(a, b *AppBuildConfig) int {
		switch {
		case a.IsDefault == b.IsDefault:
			return 0
		case a.IsDefault:
			return -1
		default:
			return 1
		}
	})
	return result, nil
}

// CreateBuildConfig 新增非默认配置（仅代码仓库来源）；成功返回合成读模型
func CreateBuildConfig(
	ctx context.Context, db *mongo.Database, w *BuildConfigWrite, operator string,
) (*AppBuildConfig, error) {
	src, err := GetBuildSource(ctx, db, w.AppID)
	if err != nil {
		return nil, err
	}
	if err = checkSourceType(src, w.AppID, w.SourceType); err != nil {
		return nil, err
	}
	if src.SourceType != SourceTypeCodeRepository {
		return nil, errors.Wrapf(ErrMultipleConfigsUnsupported, "app %s source type is %s", w.AppID, src.SourceType)
	}
	buildCfg := w.toBuildConfig()
	buildCfg.ID = bson.ObjectID{}
	buildCfg.Creator, buildCfg.Updater = operator, operator
	if err = store.Of(db, BuildConfigMeta).Create(ctx, buildCfg); err != nil {
		return nil, errors.Wrapf(err, "create app %s build config", w.AppID)
	}
	return newAppBuildConfig(src, buildCfg), nil
}

// UpdateBuildConfig 更新指定配置的名称与内容，不改来源；w.ConfigID 必填。成功返回合成读模型
func UpdateBuildConfig(
	ctx context.Context, db *mongo.Database, w *BuildConfigWrite, operator string,
) (*AppBuildConfig, error) {
	if w.ConfigID.IsZero() {
		return nil, errors.Errorf("update app %s build config: config ID is required", w.AppID)
	}
	src, err := GetBuildSource(ctx, db, w.AppID)
	if err != nil {
		return nil, err
	}
	if err = checkSourceType(src, w.AppID, w.SourceType); err != nil {
		return nil, err
	}

	buildCfg := w.toBuildConfig()
	buildCfg.Updater = operator
	if err = store.Of(db, BuildConfigMeta).Update(
		ctx, buildCfg,
		store.UpdateSelected("name", "tagConfig", "codeRepo", "image", "pipeline", "updater"),
		ByApp(w.AppID), store.ByID(buildCfg.ID), notDeleted(),
	); err != nil {
		return nil, errors.Wrapf(err, "update app %s build config %s", w.AppID, buildCfg.ID.Hex())
	}
	return GetAppBuildConfig(ctx, db, w.AppID, WithConfigID(&w.ConfigID))
}

// DeleteBuildConfig 软删除配置；默认配置返回 ErrDefaultConfigUndeletable
func DeleteBuildConfig(
	ctx context.Context, db *mongo.Database, appID string, configID bson.ObjectID, operator string,
) error {
	src, err := GetBuildSource(ctx, db, appID)
	if err != nil {
		return err
	}
	if src.IsDefault(configID) {
		return errors.Wrapf(ErrDefaultConfigUndeletable, "app %s build config %s", appID, configID.Hex())
	}
	if err = store.Of(db, BuildConfigMeta).Update(
		ctx, &BuildConfig{Deleted: true, Updater: operator}, store.UpdateSelected("deleted", "updater"),
		ByApp(appID), store.ByID(configID), notDeleted(),
	); err != nil {
		return errors.Wrapf(err, "delete app %s build config %s", appID, configID.Hex())
	}
	return nil
}

// SetDefaultBuildConfig 设为默认；已是默认返回 ErrConfigAlreadyDefault
func SetDefaultBuildConfig(ctx context.Context, db *mongo.Database, appID string, configID bson.ObjectID) error {
	src, err := GetBuildSource(ctx, db, appID)
	if err != nil {
		return err
	}
	if src.IsDefault(configID) {
		return errors.Wrapf(ErrConfigAlreadyDefault, "app %s build config %s", appID, configID.Hex())
	}
	exists, err := store.Of(db, BuildConfigMeta).Exists(ctx, ByApp(appID), store.ByID(configID), notDeleted())
	if err != nil {
		return errors.Wrapf(err, "check app %s build config %s", appID, configID.Hex())
	}
	if !exists {
		return errors.Wrapf(ErrConfigNotFound, "app %s build config %s", appID, configID.Hex())
	}
	if err = store.Of(db, BuildSourceMeta).Update(
		ctx, &BuildSource{DefaultConfigID: &configID}, store.UpdateSelected("defaultConfigID"), ByApp(appID),
	); err != nil {
		return errors.Wrapf(err, "set app %s default build config %s", appID, configID.Hex())
	}
	return nil
}

// BranchUpdate 记录本次切换代码库时的分支变更，供更新和审计使用。
type BranchUpdate struct {
	ConfigID bson.ObjectID `json:"configID"`
	Before   string        `json:"before"`
	After    string        `json:"after"`
}

// PrepareBranchUpdates 校验指定配置属于当前应用且未删除，返回实际需要修改的默认分支。
func PrepareBranchUpdates(
	ctx context.Context, db *mongo.Database, appID string, branches map[bson.ObjectID]string,
) ([]BranchUpdate, error) {
	if len(branches) == 0 {
		return nil, nil
	}
	configs, err := store.Of(db, BuildConfigMeta).List(ctx, ByApp(appID), notDeleted(),
		store.Where("_id", bson.M{"$in": lo.Keys(branches)}), store.SelectFields("_id", "codeRepo.defaultBranch"))
	if err != nil {
		return nil, errors.Wrapf(err, "load branch updates for app %s", appID)
	}
	if len(configs) != len(branches) {
		return nil, errors.Wrapf(ErrConfigNotFound, "resolve branch updates for app %s", appID)
	}
	changes := make([]BranchUpdate, 0, len(configs))
	for _, cfg := range configs {
		if cfg.CodeRepoBuild == nil {
			return nil, errors.Wrapf(ErrSourceTypeMismatch, "config %s has no repository options", cfg.ID.Hex())
		}
		before, after := cfg.CodeRepoBuild.DefaultBranch, branches[cfg.ID]
		if before != after {
			changes = append(changes, BranchUpdate{ConfigID: cfg.ID, Before: before, After: after})
		}
	}
	return changes, nil
}

// UpdateBuildSource 先修改指定分支，再更新共享来源。涉及 build_configs、build_sources。
// 跨集合写入非原子，失败时也返回已确认写入的分支，供调用方审计。
func UpdateBuildSource(
	ctx context.Context, db *mongo.Database, src *BuildSource, changes []BranchUpdate, operator string,
) ([]BranchUpdate, error) {
	existing, err := GetBuildSource(ctx, db, src.AppID)
	if err != nil {
		return nil, err
	}
	if existing.SourceType != src.SourceType {
		return nil, errors.Wrapf(ErrSourceTypeMismatch, "app %s source type is %s, got %s",
			src.AppID, existing.SourceType, src.SourceType)
	}
	if !src.UpdatedAt.IsZero() && !existing.UpdatedAt.Equal(src.UpdatedAt) {
		return nil, errors.Wrapf(ErrBuildSourceConflict, "source of app %s changed", src.AppID)
	}
	configs := store.Of(db, BuildConfigMeta)
	for i, change := range changes {
		err = configs.Update(
			ctx, bson.M{"codeRepo.defaultBranch": change.After, "updater": operator},
			ByApp(src.AppID), notDeleted(), store.ByID(change.ConfigID),
			store.Where("codeRepo.defaultBranch", change.Before),
		)
		if errors.Is(err, ErrConfigNotFound) {
			return changes[:i], errors.Wrapf(ErrBuildSourceConflict, "config %s changed", change.ConfigID.Hex())
		}
		if err != nil {
			return changes[:i], errors.Wrapf(err, "update branch of config %s", change.ConfigID.Hex())
		}
	}
	if err = store.Of(db, BuildSourceMeta).Update(
		ctx, src, store.UpdateSelected("codeRepo", "pipelineID"),
		ByApp(src.AppID), store.Where("sourceType", src.SourceType), store.Where("updatedAt", existing.UpdatedAt),
	); err != nil {
		if errors.Is(err, ErrConfigNotFound) {
			return changes, errors.Wrapf(ErrBuildSourceConflict, "source of app %s changed", src.AppID)
		}
		return changes, errors.Wrapf(err, "update app %s build source", src.AppID)
	}
	return changes, nil
}

// switchBuildSource 切换来源类型：先写临时名新配置 → 改来源指向它 → 软删其余并改名为 default。
// 改来源失败则删掉临时配置；改来源成功后可读；软删/改名失败可对同目标类型重试收尾。
// 类型未变且已收尾干净时返回 ErrSourceTypeMismatch。
func switchBuildSource(
	ctx context.Context, db *mongo.Database, w *SwitchBuildSourceWrite, operator string,
) (*AppBuildConfig, error) {
	sources := store.Of(db, BuildSourceMeta)
	existing, err := sources.Get(ctx, ByApp(w.AppID))
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build source", w.AppID)
	}
	if existing.SourceType == w.SourceType {
		return finishInterruptedSwitch(ctx, db, existing, operator)
	}

	configs := store.Of(db, BuildConfigMeta)
	src, buildCfg := w.toAppBuildConfig().split()
	buildCfg.ID = bson.NewObjectID()
	buildCfg.Name = switchConfigTempName(buildCfg.ID)
	buildCfg.Creator, buildCfg.Updater = operator, operator
	if err = configs.Create(ctx, buildCfg); err != nil {
		return nil, errors.Wrapf(err, "create app %s switching build config", w.AppID)
	}

	src.DefaultConfigID = &buildCfg.ID
	if err = sources.Update(
		ctx, src, store.UpdateSelected("sourceType", "codeRepo", "pipelineID", "defaultConfigID"), ByApp(w.AppID),
	); err != nil {
		if delErr := configs.DeleteIfExists(ctx, ByApp(w.AppID), store.ByID(buildCfg.ID)); delErr != nil {
			return nil, errors.Wrapf(err,
				"update app %s build source (rollback switching config also failed: %v)", w.AppID, delErr)
		}
		return nil, errors.Wrapf(err, "update app %s build source", w.AppID)
	}

	if err = finalizeSwitchedDefaultConfig(ctx, db, w.AppID, buildCfg.ID, operator); err != nil {
		return nil, err
	}
	buildCfg.Name = DefaultConfigName
	return newAppBuildConfig(src, buildCfg), nil
}

func switchConfigTempName(id bson.ObjectID) string {
	return "_" + id.Hex()
}

// finishInterruptedSwitch 类型已是目标时：有未收尾状态则补完，否则 ErrSourceTypeMismatch
func finishInterruptedSwitch(
	ctx context.Context, db *mongo.Database, src *BuildSource, operator string,
) (*AppBuildConfig, error) {
	if src.DefaultConfigID == nil {
		return nil, errors.Wrapf(ErrSourceTypeMismatch, "app %s source type is already %s",
			src.AppID, src.SourceType)
	}
	configs := store.Of(db, BuildConfigMeta)
	current, err := configs.Get(ctx, ByApp(src.AppID), store.ByID(*src.DefaultConfigID), notDeleted())
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s default build config during switch retry", src.AppID)
	}
	others, err := configs.Count(
		ctx, ByApp(src.AppID), notDeleted(), store.Where("_id", bson.M{"$ne": current.ID}),
	)
	if err != nil {
		return nil, errors.Wrapf(err, "count app %s other build configs during switch retry", src.AppID)
	}
	if others == 0 && current.Name == DefaultConfigName {
		return nil, errors.Wrapf(ErrSourceTypeMismatch, "app %s source type is already %s",
			src.AppID, src.SourceType)
	}
	if err = finalizeSwitchedDefaultConfig(ctx, db, src.AppID, current.ID, operator); err != nil {
		return nil, err
	}
	current.Name = DefaultConfigName
	return newAppBuildConfig(src, current), nil
}

// finalizeSwitchedDefaultConfig 软删 keepID 以外的配置，并把 keepID 改名为 default
func finalizeSwitchedDefaultConfig(
	ctx context.Context, db *mongo.Database, appID string, keepID bson.ObjectID, operator string,
) error {
	configs := store.Of(db, BuildConfigMeta)
	if _, err := configs.UpdateMany(
		ctx, &BuildConfig{Deleted: true, Updater: operator}, store.UpdateSelected("deleted", "updater"),
		ByApp(appID), notDeleted(), store.Where("_id", bson.M{"$ne": keepID}),
	); err != nil {
		return errors.Wrapf(err, "delete superseded build configs of app %s", appID)
	}
	if err := configs.Update(
		ctx, &BuildConfig{Name: DefaultConfigName, Updater: operator},
		store.UpdateSelected("name", "updater"),
		ByApp(appID), store.ByID(keepID), notDeleted(),
	); err != nil {
		return errors.Wrapf(err, "rename app %s switched build config %s", appID, keepID.Hex())
	}
	return nil
}

func checkSourceType(src *BuildSource, appID string, sourceType SourceType) error {
	if src.SourceType != sourceType {
		return errors.Wrapf(ErrSourceTypeMismatch, "app %s source type is %s, got %s",
			appID, src.SourceType, sourceType)
	}
	return nil
}
