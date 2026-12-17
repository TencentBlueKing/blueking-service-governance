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

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelineparam"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/crypto"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var (
	// ErrConfigNotFound 构建配置未找到
	ErrConfigNotFound = errors.New("build config not found")
	// ErrConfigNameDuplicated 同一应用下已有同名的构建配置
	ErrConfigNameDuplicated = errors.New("build config name already exists")
	// ErrRecordNotFound 构建记录未找到。调用方据此区分「记录不存在」与 DB 瞬时故障
	ErrRecordNotFound = errors.New("build record not found")
)

// BuildConfigStore 构建配置存储
type BuildConfigStore = store.GenericStore[BuildConfig]

// BuildConfigMeta 构建配置存储元数据（镜像密码对称加密）。
// 索引：appID+name 部分唯一（仅 deleted=false）、appID 普通。
var BuildConfigMeta = store.Meta[BuildConfig]{
	Collection:   "build_configs",
	TenantScoped: true,
	NotFound:     ErrConfigNotFound,
	Duplicate:    ErrConfigNameDuplicated,
	Encode:       []func(*BuildConfig) error{encryptImagePassword},
	Decode:       []func(*BuildConfig) error{decryptImagePassword},
}

func encryptImagePassword(cfg *BuildConfig) (err error) {
	if cfg.Image != nil {
		cfg.Image.Password, err = crypto.OnDemand(config.G.Encrypt.Secret, crypto.AESEncrypt, cfg.Image.Password)
	}
	return errors.Wrap(err, "encrypt image password")
}

func decryptImagePassword(cfg *BuildConfig) (err error) {
	if cfg.Image != nil {
		cfg.Image.Password, err = crypto.OnDemand(config.G.Encrypt.Secret, crypto.AESDecrypt, cfg.Image.Password)
	}
	return errors.Wrap(err, "decrypt image password")
}

// ByApp 按应用 ID 匹配构建配置或构建记录
func ByApp(appID string) store.Opt {
	return store.Where("appID", appID)
}

// notDeleted 只匹配未删除的构建配置
func notDeleted() store.Opt {
	return store.Where("deleted", false)
}

// BuildSourceStore 构建来源存储
type BuildSourceStore = store.GenericStore[BuildSource]

// BuildSourceMeta 构建来源存储元数据（缺来源即 ErrConfigNotFound；索引 appID 唯一）。
var BuildSourceMeta = store.Meta[BuildSource]{
	Collection:   "build_sources",
	TenantScoped: true,
	NotFound:     ErrConfigNotFound,
}

// GetAppBuildConfig 读取来源与默认配置的合成视图；无默认或已删返回 ErrConfigNotFound。
// TODO: 调用方改为按配置 ID 读后，这里只保留确实需要默认的场景
func GetAppBuildConfig(ctx context.Context, db *mongo.Database, appID string) (*AppBuildConfig, error) {
	src, err := store.Of(db, BuildSourceMeta).Get(ctx, ByApp(appID))
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build source", appID)
	}
	if src.DefaultConfigID == nil {
		return nil, errors.Wrapf(ErrConfigNotFound, "app %s has no default build config", appID)
	}
	cfg, err := store.Of(db, BuildConfigMeta).Get(ctx, ByApp(appID), store.ByID(*src.DefaultConfigID), notDeleted())
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s default build config %s", appID, src.DefaultConfigID.Hex())
	}
	return newAppBuildConfig(src, cfg), nil
}

// GetAppBuildConfigForBuild 读取本次构建要使用的完整配置。
// buildConfigID 为空或全空白时走默认配置。非空标识按 appID + _id + deleted:false 读取并与构建来源合成。
// 非法 hex 返回 ErrInvalidBuildConfigID；不存在、已软删除、属于其他应用或没有默认配置时返回 ErrConfigNotFound。
func GetAppBuildConfigForBuild(
	ctx context.Context, db *mongo.Database, appID, buildConfigID string,
) (*AppBuildConfig, error) {
	oid, err := ParseOptionalBuildConfigID(buildConfigID)
	if err != nil {
		return nil, errors.Wrapf(err, "parse build config id for app %s", appID)
	}
	if oid == nil {
		cfg, getErr := GetAppBuildConfig(ctx, db, appID)
		if getErr != nil {
			return nil, errors.Wrapf(getErr, "get default build config for app %s", appID)
		}
		return cfg, nil
	}

	src, err := store.Of(db, BuildSourceMeta).Get(ctx, ByApp(appID))
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build source", appID)
	}
	cfg, err := store.Of(db, BuildConfigMeta).Get(ctx, ByApp(appID), store.ByID(*oid), notDeleted())
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build config %s", appID, oid.Hex())
	}
	return newAppBuildConfig(src, cfg), nil
}

// ListBuildConfigNames 按应用读取构建配置名称（含已软删除）。
// ids 为空时返回空 map；非空时只查询这些 ID，返回 ID → name。
func ListBuildConfigNames(
	ctx context.Context, db *mongo.Database, appID string, ids []bson.ObjectID,
) (map[bson.ObjectID]string, error) {
	if len(ids) == 0 {
		return map[bson.ObjectID]string{}, nil
	}
	configs, err := store.Of(db, BuildConfigMeta).List(
		ctx,
		ByApp(appID),
		store.Where("_id", bson.M{"$in": lo.Uniq(ids)}),
		store.SelectFields("_id", "name"),
	)
	if err != nil {
		return nil, errors.Wrapf(err, "list build configs of app %s", appID)
	}
	return lo.SliceToMap(configs, func(cfg BuildConfig) (bson.ObjectID, string) {
		return cfg.ID, cfg.Name
	}), nil
}

// ListAppBuildConfigNameMap 读取应用全部构建配置的名称（含已软删除），键为配置 ID 的 hex。
func ListAppBuildConfigNameMap(ctx context.Context, db *mongo.Database, appID string) (map[string]string, error) {
	configs, err := store.Of(db, BuildConfigMeta).List(ctx, ByApp(appID), store.SelectFields("_id", "name"))
	if err != nil {
		return nil, errors.Wrapf(err, "list build configs for app %s", appID)
	}
	return lo.SliceToMap(configs, func(cfg BuildConfig) (string, string) {
		return cfg.ID.Hex(), cfg.Name
	}), nil
}

// CreateAppBuildConfig 为新应用写入来源与名为 default 的配置；来源失败则回滚配置
func CreateAppBuildConfig(ctx context.Context, db *mongo.Database, cfg *AppBuildConfig, operator string) error {
	src, buildCfg := cfg.split()
	buildCfg.Name = DefaultConfigName
	buildCfg.Creator, buildCfg.Updater = operator, operator

	configs := store.Of(db, BuildConfigMeta)
	if err := configs.Create(ctx, buildCfg); err != nil {
		return errors.Wrapf(err, "create app %s build config", cfg.AppID)
	}
	src.DefaultConfigID = &buildCfg.ID
	if err := store.Of(db, BuildSourceMeta).Create(ctx, src); err != nil {
		if delErr := configs.DeleteIfExists(ctx, ByApp(cfg.AppID), store.ByID(buildCfg.ID)); delErr != nil {
			return errors.Wrapf(err, "create app %s build source (rollback build config also failed: %v)",
				cfg.AppID, delErr)
		}
		return errors.Wrapf(err, "create app %s build source", cfg.AppID)
	}
	cfg.ConfigID, cfg.ConfigName = buildCfg.ID, buildCfg.Name
	return nil
}

// UpdateAppBuildConfig 整包更新来源 + 指定配置（cfg.ConfigID 必填，名称不变）。
// 类型变化走 switchBuildSource。供 PUT /apps/:appID/build-configs 使用。
func UpdateAppBuildConfig(ctx context.Context, db *mongo.Database, cfg *AppBuildConfig, operator string) error {
	if cfg.ConfigID.IsZero() {
		return errors.Errorf("update app %s build config: config ID is required", cfg.AppID)
	}
	sources := store.Of(db, BuildSourceMeta)
	existing, err := sources.Get(ctx, ByApp(cfg.AppID))
	if err != nil {
		return errors.Wrapf(err, "get app %s build source", cfg.AppID)
	}
	if existing.SourceType != cfg.SourceType {
		result, switchErr := switchBuildSource(ctx, db, switchBuildSourceWriteFromApp(cfg), operator)
		if switchErr != nil {
			return switchErr
		}
		*cfg = *result
		return nil
	}
	src, buildCfg := cfg.split()
	buildCfg.Updater = operator

	configs := store.Of(db, BuildConfigMeta)
	if err = configs.Update(
		ctx, buildCfg,
		store.UpdateSelected("tagConfig", "codeRepo", "image", "pipeline", "updater"),
		ByApp(cfg.AppID), store.ByID(buildCfg.ID), notDeleted(),
	); err != nil {
		return errors.Wrapf(err, "update app %s build config %s", cfg.AppID, buildCfg.ID.Hex())
	}
	cfg.UpdatedAt, cfg.Updater = buildCfg.UpdatedAt, operator
	if err = sources.Update(
		ctx, src, store.UpdateSelected("sourceType", "codeRepo", "pipelineID"), ByApp(cfg.AppID),
	); err != nil {
		return errors.Wrapf(err, "update app %s build source", cfg.AppID)
	}
	return nil
}

// DeleteAppBuildConfigs 删除来源与全部配置（不存在不报错）。先删配置再删来源，中途失败可留下无配置的来源。
func DeleteAppBuildConfigs(ctx context.Context, db *mongo.Database, appID string) error {
	if _, err := store.Of(db, BuildConfigMeta).DeleteMany(ctx, ByApp(appID)); err != nil {
		return errors.Wrapf(err, "delete app %s build configs", appID)
	}
	if err := store.Of(db, BuildSourceMeta).DeleteIfExists(ctx, ByApp(appID)); err != nil {
		return errors.Wrapf(err, "delete app %s build source", appID)
	}
	return nil
}

// RecordStore 构建记录存储
type RecordStore = store.GenericStore[Record]

// RecordMeta 构建记录的存储元数据。
//
// 索引（由 golang-migrate 维护）：
// - 唯一：appID + buildID
// - 普通、非唯一、非稀疏：appID_1_buildConfigID_1（由迁移 000036 创建）
var RecordMeta = store.Meta[Record]{
	Collection:   "build_records",
	TenantScoped: true,
	NotFound:     ErrRecordNotFound,
}

// RecordCounterCollection 构建序号计数器的集合名，文档的 _id 为应用 ID
const RecordCounterCollection = "build_counters"

// ByBuild 按应用 ID 与构建 ID 匹配构建记录
func ByBuild(appID, buildID string) store.Opt {
	return store.Combine(ByApp(appID), store.Where("buildID", buildID))
}

// RecordKeywordMatches 按制品信息、操作人模糊匹配构建记录，keyword 为空时不过滤
func RecordKeywordMatches(keyword string) store.Opt {
	return store.ContainsIgnoreCase(keyword, "artifact", "operator")
}

// CreateRecord 为记录分配该应用的下一个构建序号（原子操作，并发安全）后创建构建记录
func CreateRecord(ctx context.Context, db *mongo.Database, record *Record) error {
	num, err := store.NewCounter(db, RecordCounterCollection).Next(ctx, record.AppID)
	if err != nil {
		return errors.Wrapf(err, "get next build num for app %s", record.AppID)
	}
	record.Num = num
	if err = store.Of(db, RecordMeta).Create(ctx, record); err != nil {
		return errors.Wrapf(err, "create app %s build record %s", record.AppID, record.BuildID)
	}
	return nil
}

// UpdateRecord 更新已存在的应用构建记录的序号、状态、额外信息与结束时间，记录不存在时返回 ErrRecordNotFound。
// UpdateSelected 只含 num、status、extras、endedAt，不包含 buildConfigID 与 buildConfigName
func UpdateRecord(ctx context.Context, records *RecordStore, record *Record) error {
	if err := records.Update(
		ctx, record, store.UpdateSelected("num", "status", "extras", "endedAt"), ByBuild(record.AppID, record.BuildID),
	); err != nil {
		return errors.Wrapf(err, "update app %s build record %s", record.AppID, record.BuildID)
	}
	return nil
}

// UpdateRecordImageDigest 回写构建产物的镜像 digest，仅在尚未记录时写入，先写入的生效。
// UpdateSelected 只含 imageDigest，不包含 buildConfigID 与 buildConfigName。
// 记录不存在或已记录过 digest 时返回 ErrRecordNotFound
func UpdateRecordImageDigest(ctx context.Context, records *RecordStore, appID, buildID, digest string) error {
	if err := records.Update(
		ctx, &Record{ImageDigest: digest}, store.UpdateSelected("imageDigest"),
		ByBuild(appID, buildID), store.Where("imageDigest", bson.M{"$in": bson.A{nil, ""}}),
	); err != nil {
		return errors.Wrapf(err, "update app %s build record %s image digest", appID, buildID)
	}
	return nil
}

// LatestSucceededRecordsByImages 找出产出各镜像的成功构建记录，digestByTag 为镜像 tag 到 digest 的映射，
// 返回 tag 到构建记录的映射，关联不上的 tag 不出现在结果中。
//
// 构建缓存全部命中时，不同 tag 的构建可能产出同一 digest，因此 tag 与 digest 须成对匹配；同一 tag 多条命中时取最近结束的。
// 查询只能用到索引的 appID 前缀，单个应用的构建记录量有限，不另建索引
func LatestSucceededRecordsByImages(
	ctx context.Context, records *RecordStore, appID string, digestByTag map[string]string,
) (map[string]*Record, error) {
	tagField := "params." + pipelineparam.ImageTag
	tags := lo.Keys(lo.OmitByValues(digestByTag, []string{""}))
	if len(tags) == 0 {
		return map[string]*Record{}, nil
	}
	// 排序只为让生成的过滤条件稳定
	slices.Sort(tags)
	pairs := lo.Map(tags, func(tag string, _ int) bson.D {
		return bson.D{{Key: tagField, Value: tag}, {Key: "imageDigest", Value: digestByTag[tag]}}
	})
	list, err := records.ListLatestBy(
		ctx, []string{tagField},
		ByApp(appID),
		store.Where("status", StatusSuccess),
		store.Where("$or", pairs),
		store.Desc("endedAt"),
	)
	if err != nil {
		return nil, errors.Wrapf(err, "list app %s latest succeeded build records by images", appID)
	}
	return lo.SliceToMap(list, func(r Record) (string, *Record) { return r.Params[pipelineparam.ImageTag], &r }), nil
}
