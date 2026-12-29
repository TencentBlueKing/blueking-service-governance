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
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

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

// ByBuildConfig 按构建配置 ID 匹配构建记录；configID 为 nil 或零值时不过滤
func ByBuildConfig(configID *bson.ObjectID) store.Opt {
	if configID == nil || configID.IsZero() {
		return store.CondOpt{}
	}
	return store.Where("buildConfigID", *configID)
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

type getAppBuildConfigOptions struct {
	configID *bson.ObjectID
}

// GetConfigOption 读取应用构建配置的可选参数。
type GetConfigOption func(*getAppBuildConfigOptions)

// WithConfigID 指定要读取的构建配置 ID；为 nil 时使用默认配置，非 nil 零值返回 ErrConfigNotFound。
func WithConfigID(id *bson.ObjectID) GetConfigOption {
	return func(o *getAppBuildConfigOptions) {
		o.configID = id
	}
}

// GetAppBuildConfig 读取来源与构建配置的合成视图。
// 未指定 WithConfigID 或传入 nil 时读取默认配置；传入非 nil 时按 appID + _id + deleted:false 读取。
// 来源缺失、配置不存在/已删除或无默认配置时返回 ErrConfigNotFound。
func GetAppBuildConfig(
	ctx context.Context, db *mongo.Database, appID string, opts ...GetConfigOption,
) (*AppBuildConfig, error) {
	var opt getAppBuildConfigOptions
	for _, fn := range opts {
		if fn != nil {
			fn(&opt)
		}
	}

	src, err := store.Of(db, BuildSourceMeta).Get(ctx, ByApp(appID))
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build source", appID)
	}

	var targetID bson.ObjectID
	if opt.configID == nil {
		if src.DefaultConfigID == nil || src.DefaultConfigID.IsZero() {
			return nil, errors.Wrapf(ErrConfigNotFound, "app %s has no default build config", appID)
		}
		targetID = *src.DefaultConfigID
	} else {
		if opt.configID.IsZero() {
			return nil, errors.Wrapf(ErrConfigNotFound, "app %s build config id is zero", appID)
		}
		targetID = *opt.configID
	}

	cfg, err := store.Of(db, BuildConfigMeta).Get(ctx, ByApp(appID), store.ByID(targetID), notDeleted())
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build config %s", appID, targetID.Hex())
	}
	return newAppBuildConfig(src, cfg), nil
}

// BuildConfigNames 构建配置 ID 到名称的映射（含已软删除配置）。
type BuildConfigNames map[bson.ObjectID]string

// NameOf 返回配置 ID 对应的名称；id 为 nil、零值或未命中时返回空字符串。
func (n BuildConfigNames) NameOf(id *bson.ObjectID) string {
	if id == nil || id.IsZero() {
		return ""
	}
	return n[*id]
}

// ListBuildConfigNames 按应用批量读取构建配置名称（含已软删除）。
// 会自动忽略 nil 与零值 ID 并去重；无有效 ID 时直接返回空映射，不查库。
func ListBuildConfigNames(
	ctx context.Context, db *mongo.Database, appID string, ids []*bson.ObjectID,
) (BuildConfigNames, error) {
	validIDs := lo.Uniq(lo.FilterMap(ids, func(id *bson.ObjectID, _ int) (bson.ObjectID, bool) {
		if id == nil || id.IsZero() {
			return bson.NilObjectID, false
		}
		return *id, true
	}))
	if len(validIDs) == 0 {
		return BuildConfigNames{}, nil
	}
	configs, err := store.Of(db, BuildConfigMeta).List(
		ctx,
		ByApp(appID),
		store.Where("_id", bson.M{"$in": validIDs}),
		store.SelectFields("_id", "name"),
	)
	if err != nil {
		return nil, errors.Wrapf(err, "list build configs of app %s", appID)
	}
	return BuildConfigNames(lo.SliceToMap(configs, func(cfg BuildConfig) (bson.ObjectID, string) {
		return cfg.ID, cfg.Name
	})), nil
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
// - 普通：appID + buildConfigID + createdAt（由迁移 000037 创建）
// - 复合：appID + status + imageDigest + endedAt（由迁移 000037 创建）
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

// ListBuildRecords 按配置 ID 筛选，并按构建配置名、制品或触发人模糊搜索构建记录。
func ListBuildRecords(
	ctx context.Context, db *mongo.Database, appID string, configID *bson.ObjectID, keyword string, page, size int64,
) (*store.Page[Record], error) {
	opts := []store.Opt{ByApp(appID), ByBuildConfig(configID), store.Desc("createdAt")}
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		// 与列表展示一致，历史记录也能按已软删除的配置名搜索。
		configs, err := store.Of(db, BuildConfigMeta).List(
			ctx, ByApp(appID), store.ContainsIgnoreCase(keyword, "name"), store.SelectFields("_id"),
		)
		if err != nil {
			return nil, errors.Wrapf(err, "search build configs of app %s", appID)
		}
		ids := lo.Map(configs, func(cfg BuildConfig, _ int) bson.ObjectID { return cfg.ID })
		match := bson.M{"$regex": regexp.QuoteMeta(keyword), "$options": "i"}
		opts = append(opts, store.Where("$or", bson.A{
			bson.M{"artifact": match},
			bson.M{"operator": match},
			bson.M{"buildConfigID": bson.M{"$in": ids}},
		}))
	}
	return store.Of(db, RecordMeta).ListPage(ctx, page, size, opts...)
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

// UpdateRecord 更新已存在的应用构建记录的序号、状态、额外信息与结束时间，记录不存在时返回 ErrRecordNotFound
func UpdateRecord(ctx context.Context, records *RecordStore, record *Record) error {
	if err := records.Update(
		ctx, record, store.UpdateSelected("num", "status", "extras", "endedAt"), ByBuild(record.AppID, record.BuildID),
	); err != nil {
		return errors.Wrapf(err, "update app %s build record %s", record.AppID, record.BuildID)
	}
	return nil
}

// UpdateRecordImageDigest 回写构建产物的镜像 digest，仅在尚未记录时写入，先写入的生效。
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

// ImageRef 标识一个具体的镜像快照（tag + digest）。
type ImageRef struct {
	Tag    string
	Digest string
}

// ListImageRefsByBuildConfig 找出本应用中最新成功构建归属指定构建配置的镜像引用（tag + digest）。
//
// 同一 (tag, digest) 多条成功构建时按 endedAt 降序只认最新一条，
// 避免同镜像先由配置 A 构建、后由配置 B 覆盖构建后仍被归属到配置 A。
func ListImageRefsByBuildConfig(
	ctx context.Context, records *RecordStore, appID string, configID bson.ObjectID,
) ([]ImageRef, error) {
	tagField := "params." + pipelineparam.ImageTag
	list, err := records.ListLatestBy(
		ctx, []string{tagField, "imageDigest"},
		ByApp(appID),
		store.Where("status", StatusSuccess),
		store.Where("imageDigest", bson.M{"$nin": bson.A{nil, ""}}),
		store.Desc("endedAt"),
		store.SelectFields(tagField, "imageDigest", "buildConfigID"),
	)
	if err != nil {
		return nil, errors.Wrapf(
			err,
			"list app %s latest succeeded build records for config %s",
			appID,
			configID.Hex(),
		)
	}

	refs := lo.FilterMap(list, func(r Record, _ int) (ImageRef, bool) {
		tag := r.Params[pipelineparam.ImageTag]
		if tag == "" || r.BuildConfigID == nil || *r.BuildConfigID != configID {
			return ImageRef{}, false
		}
		return ImageRef{Tag: tag, Digest: r.ImageDigest}, true
	})
	slices.SortFunc(refs, func(a, b ImageRef) int {
		return cmp.Or(cmp.Compare(a.Tag, b.Tag), cmp.Compare(a.Digest, b.Digest))
	})
	return refs, nil
}
