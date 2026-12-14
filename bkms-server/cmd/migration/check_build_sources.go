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

package migration

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cobra"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/database"
)

const (
	buildSourceProblemMissingSource  = "missing_source"
	buildSourceProblemLegacyFields   = "legacy_fields"
	buildSourceProblemMissingDeleted = "missing_deleted"
	buildSourceProblemMissingName    = "missing_name"
	buildSourceProblemOrphanSource   = "orphan_source"
	buildSourceProblemDanglingConfig = "dangling_default_config"
)

type checkBuildSourcesFinding struct {
	AppID    string
	ConfigID string
	Problem  string
	Action   string
}

type checkBuildSourcesSummary struct {
	Findings []checkBuildSourcesFinding
	Fixed    bool
}

// legacyCodeRepo 只解码迁移前存放在 build_configs.codeRepo 上、现已移到 build_sources 的字段
type legacyCodeRepo struct {
	Type      *string `bson:"type"`
	RepoAlias *string `bson:"repoAlias"`
	RepoURL   *string `bson:"repoURL"`
}

func (r *legacyCodeRepo) present() bool {
	return r != nil && (r.Type != nil || r.RepoAlias != nil || r.RepoURL != nil)
}

// legacyPipeline 只解码迁移前存放在 build_configs.pipeline 上、现已移到 build_sources 的字段
type legacyPipeline struct {
	PipelineID *string `bson:"pipelineID"`
}

func (p *legacyPipeline) present() bool {
	return p != nil && p.PipelineID != nil
}

type rawBuildConfig struct {
	ID           bson.ObjectID   `bson:"_id"`
	AppID        string          `bson:"appID"`
	TenantID     string          `bson:"tenantID"`
	Name         string          `bson:"name"`
	Deleted      *bool           `bson:"deleted"`
	SourceType   *string         `bson:"sourceType"`
	PipelineType *string         `bson:"pipelineType"`
	CodeRepo     *legacyCodeRepo `bson:"codeRepo"`
	Pipeline     *legacyPipeline `bson:"pipeline"`
	CreatedAt    time.Time       `bson:"createdAt"`
	UpdatedAt    time.Time       `bson:"updatedAt"`
}

func (c *rawBuildConfig) hasLegacyFields() bool {
	return c.SourceType != nil || c.PipelineType != nil || c.CodeRepo.present() || c.Pipeline.present()
}

// legacySourceFields 返回旧字段对应的 build_sources 字段，没有旧代码库、流水线字段时不含 codeRepo、pipeline
func (c *rawBuildConfig) legacySourceFields() bson.M {
	fields := bson.M{"sourceType": lo.FromPtr(c.SourceType)}
	if c.CodeRepo.present() {
		fields["codeRepo"] = bson.M{
			"type":      lo.FromPtr(c.CodeRepo.Type),
			"repoAlias": lo.FromPtr(c.CodeRepo.RepoAlias),
			"repoURL":   lo.FromPtr(c.CodeRepo.RepoURL),
		}
	}
	if c.Pipeline.present() {
		fields["pipelineID"] = *c.Pipeline.PipelineID
	}
	return fields
}

type rawBuildSource struct {
	ID              bson.ObjectID  `bson:"_id"`
	AppID           string         `bson:"appID"`
	DefaultConfigID *bson.ObjectID `bson:"defaultConfigID"`
	UpdatedAt       time.Time      `bson:"updatedAt"`
}

type rawApp struct {
	ID string `bson:"id"`
}

// NewCheckBuildSourcesCmd 创建构建来源拆分（迁移 000035）发布后的排查与修复命令。
func NewCheckBuildSourcesCmd() *cobra.Command {
	var srvCfg string
	var fix bool

	cmd := &cobra.Command{
		Use:   "check_build_sources",
		Short: "排查或修复构建来源拆分发布期间旧版本留下的构建配置数据",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := auth.WithMaintenanceUser(cmd.Context())
			cfg, err := config.Load(ctx, srvCfg)
			if err != nil {
				return errors.Wrap(err, "load config")
			}
			if err = log.InitDefaultLogger(cfg.Logging); err != nil {
				return errors.Wrap(err, "init logger")
			}

			database.InitClient(ctx, cfg.Mongo)

			db := database.Client().Database(database.Name())
			summary, err := runCheckBuildSources(ctx, db, fix)
			if err != nil {
				return err
			}
			writeCheckBuildSourcesOutput(cmd.OutOrStdout(), summary)
			return nil
		},
	}

	cmd.Flags().StringVar(&srvCfg, "srvCfg", "", "server config file")
	cmd.Flags().BoolVar(&fix, "fix", false, "actually repair the data; default is check only")
	_ = cmd.MarkFlagRequired("srvCfg")

	return cmd
}

func writeCheckBuildSourcesOutput(w io.Writer, summary *checkBuildSourcesSummary) {
	_, _ = fmt.Fprintf(w, "problem count: %d\n", len(summary.Findings))
	for idx, f := range summary.Findings {
		_, _ = fmt.Fprintf(w, "%d. app=%s config=%s problem=%s action=%s\n",
			idx+1, f.AppID, f.ConfigID, f.Problem, f.Action)
	}
	if !summary.Fixed && len(summary.Findings) > 0 {
		_, _ = fmt.Fprintln(w, "check only. rerun with --fix to repair.")
	}
}

// runCheckBuildSources 排查发布期间旧版本 Pod 写入的构建配置数据，fix 为 true 时一并修复。
//
// 修复可重复执行：每一步修复后数据都不再命中对应的问题，中途失败重跑即可。
func runCheckBuildSources(ctx context.Context, db *mongo.Database, fix bool) (*checkBuildSourcesSummary, error) {
	c := newBuildSourceChecker(db, fix)
	configs, sources, apps, err := c.load(ctx)
	if err != nil {
		return nil, err
	}

	sourceByApp := lo.KeyBy(sources, func(s rawBuildSource) string { return s.AppID })
	for i := range configs {
		cfg := &configs[i]
		if err = c.checkConfigSource(ctx, cfg, sourceByApp); err != nil {
			return nil, err
		}
		if err = c.checkConfigFields(ctx, cfg); err != nil {
			return nil, err
		}
	}
	if err = c.checkSources(ctx, sources, configs, apps); err != nil {
		return nil, err
	}
	return c.summary, nil
}

type buildSourceChecker struct {
	configColl *mongo.Collection
	sourceColl *mongo.Collection
	appColl    *mongo.Collection
	fix        bool
	summary    *checkBuildSourcesSummary
}

func newBuildSourceChecker(db *mongo.Database, fix bool) *buildSourceChecker {
	//tenancy:allow raw-collection 一次性修复命令，需要处理所有租户的构建配置，并读写已从模型中删除的旧字段
	configColl := db.Collection(imagebuild.BuildConfigMeta.Collection)
	//tenancy:allow raw-collection 同上，修复时按配置自带的 tenantID 写入构建来源
	sourceColl := db.Collection(imagebuild.BuildSourceMeta.Collection)
	//tenancy:allow raw-collection 同上，按应用是否存在判断来源是否已无主
	appColl := db.Collection(bkmsapp.AppMeta.Collection)

	return &buildSourceChecker{
		configColl: configColl,
		sourceColl: sourceColl,
		appColl:    appColl,
		fix:        fix,
		summary:    &checkBuildSourcesSummary{Fixed: fix},
	}
}

func (c *buildSourceChecker) load(
	ctx context.Context,
) (configs []rawBuildConfig, sources []rawBuildSource, apps []rawApp, err error) {
	if err = findAll(ctx, c.configColl, &configs); err != nil {
		return nil, nil, nil, errors.Wrap(err, "list build configs")
	}
	if err = findAll(ctx, c.sourceColl, &sources); err != nil {
		return nil, nil, nil, errors.Wrap(err, "list build sources")
	}
	if err = findAll(ctx, c.appColl, &apps); err != nil {
		return nil, nil, nil, errors.Wrap(err, "list apps")
	}
	return configs, sources, apps, nil
}

func (c *buildSourceChecker) report(cfg *rawBuildConfig, problem, action string) {
	c.summary.Findings = append(c.summary.Findings, checkBuildSourcesFinding{
		AppID: cfg.AppID, ConfigID: cfg.ID.Hex(), Problem: problem, Action: action,
	})
}

// checkConfigSource 处理配置上残留的来源旧字段与缺失的来源。为同一应用补建来源后记入 sourceByApp，
// 该应用后续的配置不再重复补建
func (c *buildSourceChecker) checkConfigSource(
	ctx context.Context, cfg *rawBuildConfig, sourceByApp map[string]rawBuildSource,
) error {
	src, hasSource := sourceByApp[cfg.AppID]
	switch {
	case !hasSource && !cfg.hasLegacyFields():
		c.report(cfg, buildSourceProblemMissingSource, "none, no legacy fields to rebuild source, fix manually")
	case !hasSource:
		c.report(cfg, buildSourceProblemMissingSource, "create source from legacy fields, drop legacy fields")
		var srcID bson.ObjectID
		if c.fix {
			var err error
			if srcID, err = createSourceFromLegacy(ctx, c.sourceColl, cfg); err != nil {
				return err
			}
			if err = unsetLegacyFields(ctx, c.configColl, cfg); err != nil {
				return err
			}
		}
		sourceByApp[cfg.AppID] = rawBuildSource{
			ID: srcID, AppID: cfg.AppID, DefaultConfigID: &cfg.ID, UpdatedAt: cfg.UpdatedAt,
		}
	case cfg.hasLegacyFields() && cfg.UpdatedAt.After(src.UpdatedAt):
		c.report(cfg, buildSourceProblemLegacyFields, "update source from legacy fields, drop legacy fields")
		if c.fix {
			if err := updateSourceFromLegacy(ctx, c.sourceColl, src.ID, cfg); err != nil {
				return err
			}
			return unsetLegacyFields(ctx, c.configColl, cfg)
		}
	case cfg.hasLegacyFields():
		c.report(cfg, buildSourceProblemLegacyFields, "drop legacy fields, source is newer")
		if c.fix {
			return unsetLegacyFields(ctx, c.configColl, cfg)
		}
	}
	return nil
}

// checkConfigFields 补齐旧版本新建的配置缺少的名称与删除标记
func (c *buildSourceChecker) checkConfigFields(ctx context.Context, cfg *rawBuildConfig) error {
	if cfg.Name == "" {
		c.report(cfg, buildSourceProblemMissingName, "set name to "+imagebuild.DefaultConfigName)
		if c.fix {
			if err := setConfigField(ctx, c.configColl, cfg, "name", imagebuild.DefaultConfigName); err != nil {
				return err
			}
		}
	}
	if cfg.Deleted == nil {
		c.report(cfg, buildSourceProblemMissingDeleted, "set deleted to false")
		if c.fix {
			return setConfigField(ctx, c.configColl, cfg, "deleted", false)
		}
	}
	return nil
}

// checkSources 排查应用已删除的来源，以及默认配置不存在或已删除的来源
func (c *buildSourceChecker) checkSources(
	ctx context.Context, sources []rawBuildSource, configs []rawBuildConfig, apps []rawApp,
) error {
	configByID := lo.KeyBy(configs, func(cfg rawBuildConfig) bson.ObjectID { return cfg.ID })
	appExists := lo.SliceToMap(apps, func(a rawApp) (string, bool) { return a.ID, true })
	for _, src := range sources {
		finding := checkBuildSourcesFinding{AppID: src.AppID}
		if src.DefaultConfigID != nil {
			finding.ConfigID = src.DefaultConfigID.Hex()
		}
		switch {
		case !appExists[src.AppID]:
			// 旧版本删除应用时只删除 build_configs
			finding.Problem, finding.Action = buildSourceProblemOrphanSource, "delete source, app does not exist"
			if c.fix {
				if _, err := c.sourceColl.DeleteOne(ctx, bson.M{"_id": src.ID}); err != nil {
					return errors.Wrapf(err, "delete orphan build source of app %s", src.AppID)
				}
			}
		case src.DefaultConfigID != nil && !isLiveConfigOf(configByID, *src.DefaultConfigID, src.AppID):
			finding.Problem, finding.Action = buildSourceProblemDanglingConfig, "none, fix manually"
		default:
			continue
		}
		c.summary.Findings = append(c.summary.Findings, finding)
	}
	return nil
}

// isLiveConfigOf 判断配置存在、属于该应用且未删除
func isLiveConfigOf(configByID map[bson.ObjectID]rawBuildConfig, id bson.ObjectID, appID string) bool {
	cfg, ok := configByID[id]
	return ok && cfg.AppID == appID && !lo.FromPtr(cfg.Deleted)
}

func findAll[T any](ctx context.Context, coll *mongo.Collection, out *[]T) error {
	cursor, err := coll.Find(ctx, bson.M{})
	if err != nil {
		return errors.WithStack(err)
	}
	return errors.WithStack(cursor.All(ctx, out))
}

func createSourceFromLegacy(
	ctx context.Context, coll *mongo.Collection, cfg *rawBuildConfig,
) (bson.ObjectID, error) {
	doc := cfg.legacySourceFields()
	doc["appID"] = cfg.AppID
	doc["tenantID"] = cfg.TenantID
	doc["defaultConfigID"] = cfg.ID
	doc["createdAt"] = cfg.CreatedAt
	doc["updatedAt"] = cfg.UpdatedAt
	res, err := coll.InsertOne(ctx, doc)
	if err != nil {
		return bson.ObjectID{}, errors.Wrapf(err, "create build source of app %s", cfg.AppID)
	}
	id, ok := res.InsertedID.(bson.ObjectID)
	if !ok {
		return bson.ObjectID{}, errors.Errorf(
			"unexpected inserted ID type %T of app %s build source", res.InsertedID, cfg.AppID,
		)
	}
	return id, nil
}

func updateSourceFromLegacy(ctx context.Context, coll *mongo.Collection, id bson.ObjectID, cfg *rawBuildConfig) error {
	set := cfg.legacySourceFields()
	set["updatedAt"] = cfg.UpdatedAt
	update := bson.M{"$set": set}
	unset := bson.M{}
	for _, field := range []string{"codeRepo", "pipelineID"} {
		if _, ok := set[field]; !ok {
			unset[field] = ""
		}
	}
	if len(unset) > 0 {
		update["$unset"] = unset
	}
	res, err := coll.UpdateByID(ctx, id, update)
	if err != nil {
		return errors.Wrapf(err, "update build source of app %s", cfg.AppID)
	}
	if res.MatchedCount == 0 {
		return errors.Errorf("build source %s of app %s not found", id.Hex(), cfg.AppID)
	}
	return nil
}

func unsetLegacyFields(ctx context.Context, coll *mongo.Collection, cfg *rawBuildConfig) error {
	fields := bson.M{"sourceType": "", "pipelineType": ""}
	if cfg.CodeRepo != nil {
		fields["codeRepo.type"] = ""
		fields["codeRepo.repoAlias"] = ""
		fields["codeRepo.repoURL"] = ""
	}
	if cfg.Pipeline != nil {
		fields["pipeline.pipelineID"] = ""
	}
	if _, err := coll.UpdateByID(ctx, cfg.ID, bson.M{"$unset": fields}); err != nil {
		return errors.Wrapf(err, "drop legacy fields of build config %s", cfg.ID.Hex())
	}
	// 只有旧字段的 codeRepo、pipeline 删完后是空文档，会被读成非空的代码库或流水线构建配置
	for _, field := range []string{"codeRepo", "pipeline"} {
		empty := bson.M{"_id": cfg.ID, field: bson.M{}}
		if _, err := coll.UpdateOne(ctx, empty, bson.M{"$unset": bson.M{field: ""}}); err != nil {
			return errors.Wrapf(err, "drop empty %s of build config %s", field, cfg.ID.Hex())
		}
	}
	return nil
}

func setConfigField(ctx context.Context, coll *mongo.Collection, cfg *rawBuildConfig, field string, value any) error {
	if _, err := coll.UpdateByID(ctx, cfg.ID, bson.M{"$set": bson.M{field: value}}); err != nil {
		return errors.Wrapf(err, "set %s of build config %s", field, cfg.ID.Hex())
	}
	return nil
}
