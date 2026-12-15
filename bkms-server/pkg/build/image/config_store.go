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
)

// GetBuildSource 读取应用的构建来源，不存在时返回 ErrConfigNotFound。读取 BuildSource
func GetBuildSource(ctx context.Context, db *mongo.Database, appID string) (*BuildSource, error) {
	src, err := store.Of(db, BuildSourceMeta).Get(ctx, ByApp(appID))
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build source", appID)
	}
	return src, nil
}

// ListAppBuildConfigs 列出应用全部未删除的构建配置，默认配置排在最前，其余按创建时间升序；
// 来源不存在时返回 ErrConfigNotFound。读取 BuildSource 与 BuildConfig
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

// GetAppBuildConfigByID 读取应用的构建来源与 configID 指向的构建配置的合成；
// 来源不存在、配置不存在或已删除时返回 ErrConfigNotFound。读取 BuildSource 与 BuildConfig
func GetAppBuildConfigByID(
	ctx context.Context, db *mongo.Database, appID string, configID bson.ObjectID,
) (*AppBuildConfig, error) {
	src, err := GetBuildSource(ctx, db, appID)
	if err != nil {
		return nil, err
	}
	cfg, err := store.Of(db, BuildConfigMeta).Get(ctx, ByApp(appID), store.ByID(configID), notDeleted())
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build config %s", appID, configID.Hex())
	}
	return newAppBuildConfig(src, cfg), nil
}

// CreateBuildConfig 为应用新增一份非默认的构建配置，只写入 cfg 中属于配置的部分，并回填配置 ID、操作人与时间。
// 来源不存在时返回 ErrConfigNotFound；来源类型与 cfg 不一致时返回 ErrSourceTypeMismatch；
// 来源不是代码仓库时返回 ErrMultipleConfigsUnsupported；名称重复时返回 ErrConfigNameDuplicated。写入 BuildConfig
func CreateBuildConfig(ctx context.Context, db *mongo.Database, cfg *AppBuildConfig, operator string) error {
	src, err := GetBuildSource(ctx, db, cfg.AppID)
	if err != nil {
		return err
	}
	if err = checkSourceType(src, cfg); err != nil {
		return err
	}
	if src.SourceType != SourceTypeCodeRepository {
		return errors.Wrapf(ErrMultipleConfigsUnsupported, "app %s source type is %s", cfg.AppID, src.SourceType)
	}
	_, buildCfg := cfg.split()
	buildCfg.ID = bson.ObjectID{}
	buildCfg.Creator, buildCfg.Updater = operator, operator
	if err = store.Of(db, BuildConfigMeta).Create(ctx, buildCfg); err != nil {
		return errors.Wrapf(err, "create app %s build config", cfg.AppID)
	}
	cfg.ConfigID, cfg.IsDefault = buildCfg.ID, false
	cfg.Creator, cfg.Updater = operator, operator
	cfg.CreatedAt, cfg.UpdatedAt = buildCfg.CreatedAt, buildCfg.UpdatedAt
	return nil
}

// UpdateBuildConfig 更新 cfg.ConfigID 指向的构建配置的名称与全部内容，不修改构建来源，cfg.ConfigID 必填；
// cfg 中为空的可选配置会从库中清除。来源或配置不存在、配置已删除时返回 ErrConfigNotFound；
// 来源类型与 cfg 不一致时返回 ErrSourceTypeMismatch；名称重复时返回 ErrConfigNameDuplicated。写入 BuildConfig
func UpdateBuildConfig(ctx context.Context, db *mongo.Database, cfg *AppBuildConfig, operator string) error {
	if cfg.ConfigID.IsZero() {
		return errors.Errorf("update app %s build config: config ID is required", cfg.AppID)
	}
	src, err := GetBuildSource(ctx, db, cfg.AppID)
	if err != nil {
		return err
	}
	if err = checkSourceType(src, cfg); err != nil {
		return err
	}

	_, buildCfg := cfg.split()
	buildCfg.Updater = operator
	if err = store.Of(db, BuildConfigMeta).Update(
		ctx, buildCfg,
		store.UpdateSelected("name", "tagConfig", "codeRepo", "image", "pipeline", "updater"),
		ByApp(cfg.AppID), store.ByID(buildCfg.ID), notDeleted(),
	); err != nil {
		return errors.Wrapf(err, "update app %s build config %s", cfg.AppID, buildCfg.ID.Hex())
	}
	cfg.IsDefault = src.DefaultConfigID != nil && *src.DefaultConfigID == cfg.ConfigID
	cfg.Updater, cfg.UpdatedAt = operator, buildCfg.UpdatedAt
	return nil
}

// DeleteBuildConfig 软删除应用的一份构建配置。默认配置返回 ErrDefaultConfigUndeletable；
// 来源或配置不存在、配置已删除时返回 ErrConfigNotFound。写入 BuildConfig
func DeleteBuildConfig(
	ctx context.Context, db *mongo.Database, appID string, configID bson.ObjectID, operator string,
) error {
	src, err := GetBuildSource(ctx, db, appID)
	if err != nil {
		return err
	}
	if src.DefaultConfigID != nil && *src.DefaultConfigID == configID {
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

// SetDefaultBuildConfig 把应用的一份构建配置设为默认配置。已经是默认配置时返回 ErrConfigAlreadyDefault；
// 来源或配置不存在、配置已删除时返回 ErrConfigNotFound。写入 BuildSource
func SetDefaultBuildConfig(ctx context.Context, db *mongo.Database, appID string, configID bson.ObjectID) error {
	src, err := GetBuildSource(ctx, db, appID)
	if err != nil {
		return err
	}
	if src.DefaultConfigID != nil && *src.DefaultConfigID == configID {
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

// UpdateBuildSource 在来源类型不变的前提下更新应用的代码库或流水线，对应用的全部构建配置生效。
// 来源不存在时返回 ErrConfigNotFound；src.SourceType 与库中不一致时返回 ErrSourceTypeMismatch，
// 切换来源类型使用 UpdateAppBuildConfig。写入 BuildSource
func UpdateBuildSource(ctx context.Context, db *mongo.Database, src *BuildSource) error {
	existing, err := GetBuildSource(ctx, db, src.AppID)
	if err != nil {
		return err
	}
	if existing.SourceType != src.SourceType {
		return errors.Wrapf(ErrSourceTypeMismatch, "app %s source type is %s, got %s",
			src.AppID, existing.SourceType, src.SourceType)
	}
	if err = store.Of(db, BuildSourceMeta).Update(
		ctx, src, store.UpdateSelected("codeRepo", "pipelineID"),
		ByApp(src.AppID), store.Where("sourceType", src.SourceType),
	); err != nil {
		return errors.Wrapf(err, "update app %s build source", src.AppID)
	}
	return nil
}

// switchBuildSource 切换应用的来源类型：cfg 为切换后的来源与默认配置内容。软删除应用的全部构建配置，
// 以 cfg 的内容新建一份名为 DefaultConfigName 的默认配置。cfg.ConfigID 与 cfg.ConfigName 被忽略，
// 回填新配置的 ID、名称、操作人与时间。来源不存在时返回 ErrConfigNotFound。写入 BuildSource 与 BuildConfig
//
// 最后才改写来源：中途失败时来源仍是原类型、指向已删除的旧默认配置，重试切换即可恢复
func switchBuildSource(ctx context.Context, db *mongo.Database, cfg *AppBuildConfig, operator string) error {
	sources := store.Of(db, BuildSourceMeta)
	existing, err := sources.Get(ctx, ByApp(cfg.AppID))
	if err != nil {
		return errors.Wrapf(err, "get app %s build source", cfg.AppID)
	}
	if existing.SourceType == cfg.SourceType {
		return errors.Errorf("switch app %s build source: source type is already %s", cfg.AppID, cfg.SourceType)
	}

	configs := store.Of(db, BuildConfigMeta)
	// 先删除旧配置再新建，否则新配置会与未删除的同名旧配置冲突
	if _, err = configs.UpdateMany(
		ctx, &BuildConfig{Deleted: true, Updater: operator}, store.UpdateSelected("deleted", "updater"),
		ByApp(cfg.AppID), notDeleted(),
	); err != nil {
		return errors.Wrapf(err, "delete build configs of app %s", cfg.AppID)
	}
	src, buildCfg := cfg.split()
	buildCfg.ID, buildCfg.Name = bson.ObjectID{}, DefaultConfigName
	buildCfg.Creator, buildCfg.Updater = operator, operator
	if err = configs.Create(ctx, buildCfg); err != nil {
		return errors.Wrapf(err, "create app %s default build config", cfg.AppID)
	}

	src.DefaultConfigID = &buildCfg.ID
	if err = sources.Update(
		ctx, src, store.UpdateSelected("sourceType", "codeRepo", "pipelineID", "defaultConfigID"), ByApp(cfg.AppID),
	); err != nil {
		return errors.Wrapf(err, "update app %s build source", cfg.AppID)
	}
	cfg.ConfigID, cfg.ConfigName, cfg.IsDefault = buildCfg.ID, buildCfg.Name, true
	cfg.Creator, cfg.Updater = operator, operator
	cfg.CreatedAt, cfg.UpdatedAt = buildCfg.CreatedAt, buildCfg.UpdatedAt
	return nil
}

// checkSourceType 校验 cfg 的来源类型与应用当前的来源类型一致
func checkSourceType(src *BuildSource, cfg *AppBuildConfig) error {
	if src.SourceType != cfg.SourceType {
		return errors.Wrapf(ErrSourceTypeMismatch, "app %s source type is %s, got %s",
			cfg.AppID, src.SourceType, cfg.SourceType)
	}
	return nil
}
