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

package runtimemigrate

import (
	"cmp"
	"context"
	"slices"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
)

// Loader 跨租户批量加载迁移所需的 Application、AppModel 与框架配置文件元数据。
// 涉及集合：applications、app_models、app_config_file_defs、app_config_files。
type Loader struct {
	appStore   *bkmsapp.ApplicationStore
	modelStore *appmodel.AppModelStore
	defStore   *appcfg.AppConfigFileDefStore
	fileStore  *appcfg.AppConfigFileStore
}

// NewLoader 构造数据库加载器。
func NewLoader(db *mongo.Database) *Loader {
	return &Loader{
		appStore:   store.Of(db, bkmsapp.AppMeta),
		modelStore: store.Of(db, appmodel.AppModelMeta),
		defStore:   store.Of(db, appcfg.AppConfigFileDefMeta),
		fileStore:  store.Of(db, appcfg.AppConfigFileMeta),
	}
}

// Load 按范围跨租户批量加载所有目标应用及其关联的 AppModel、框架 def。
// 仅对存在残留 workload.*Config.fileContent 的应用按需加载默认环境的 app_config_files，避免拉取无关大正文。
func (l *Loader) Load(ctx context.Context, filter ScopeFilter) (*LoadResult, error) {
	apps, err := l.listApplications(ctx, filter)
	if err != nil {
		return nil, err
	}

	appIDs := lo.Map(apps, func(a *bkmsapp.Application, _ int) string { return a.ID })
	modelsByApp, orphanModelIDs, err := l.loadAppModels(ctx, filter, appIDs)
	if err != nil {
		return nil, err
	}

	defsByApp, err := l.loadFrameworkDefs(ctx, appIDs)
	if err != nil {
		return nil, err
	}

	// 只为真正带有残留 fileContent 的应用加载默认环境文件，避免全库扫描大文本。
	contentCheckAppIDs := make([]string, 0)
	for _, app := range apps {
		if m, ok := modelsByApp[app.ID]; ok {
			//nolint:staticcheck // 迁移扫描器需检查旧残留 FileContent
			if m.Workload.TrpcConfig.FileContent != "" || m.Workload.TafConfig.FileContent != "" {
				contentCheckAppIDs = append(contentCheckAppIDs, app.ID)
			}
		}
	}
	filesByApp, err := l.loadDefaultFrameworkFiles(ctx, contentCheckAppIDs)
	if err != nil {
		return nil, err
	}

	records := make([]AppRecord, 0, len(apps))
	for _, app := range apps {
		records = append(records, AppRecord{
			App:                   app,
			Model:                 modelsByApp[app.ID],
			FrameworkDefs:         defsByApp[app.ID],
			DefaultFrameworkFiles: filesByApp[app.ID],
		})
	}
	return &LoadResult{
		Records:           records,
		OrphanAppModelIDs: orphanModelIDs,
	}, nil
}

// LoadOne 加载单个应用及其 AppModel（用于 backfill 幂等核对与 restore 前检查）。
func (l *Loader) LoadOne(
	ctx context.Context,
	appID, tenantID string,
) (*bkmsapp.Application, *appmodel.AppModel, error) {
	app, err := l.appStore.Get(ctx, bkmsapp.ByID(appID), store.TenantOf(tenantID))
	if err != nil {
		return nil, nil, errors.Wrapf(err, "get application %s", appID)
	}
	model, err := l.modelStore.Get(ctx, appmodel.ByApp(appID), store.TenantOf(tenantID))
	if err != nil && !errors.Is(err, appmodel.ErrAppModelNotFound) {
		return nil, nil, errors.Wrapf(err, "get app model of app %s", appID)
	}
	if errors.Is(err, appmodel.ErrAppModelNotFound) {
		model = nil
	}
	return app, model, nil
}

func (l *Loader) listApplications(ctx context.Context, filter ScopeFilter) ([]*bkmsapp.Application, error) {
	opts := []store.Opt{store.TenantAll()}
	if filter.WorkspaceID != "" {
		opts = append(opts, bkmsapp.InWorkspace(filter.WorkspaceID))
	}
	uniqAppIDs := normalizeIDs(filter.AppIDs)
	if len(uniqAppIDs) > 0 {
		opts = append(opts, store.Where("id", bson.M{"$in": uniqAppIDs}))
	}

	listed, err := l.appStore.List(ctx, opts...)
	if err != nil {
		return nil, errors.Wrap(err, "list applications")
	}

	// 显式指定 appID 时，如果存在未找到的应用立即报错，避免拼写错误被静默忽略。
	if len(uniqAppIDs) > 0 {
		found := lo.SliceToMap(listed, func(a bkmsapp.Application) (string, struct{}) { return a.ID, struct{}{} })
		for _, id := range uniqAppIDs {
			if _, ok := found[id]; !ok {
				return nil, errors.Wrapf(bkmsapp.ErrAppNotFound, "requested app %s not found in scope", id)
			}
		}
	}

	apps := make([]*bkmsapp.Application, len(listed))
	for i := range listed {
		a := listed[i]
		apps[i] = &a
	}
	slices.SortFunc(apps, func(a, b *bkmsapp.Application) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return apps, nil
}

func (l *Loader) loadAppModels(
	ctx context.Context,
	filter ScopeFilter,
	appIDs []string,
) (map[string]*appmodel.AppModel, []string, error) {
	var models []appmodel.AppModel
	var err error
	if filter.IsEmpty() {
		models, err = l.modelStore.List(ctx, store.TenantAll())
	} else if len(appIDs) > 0 {
		models, err = l.modelStore.List(ctx, store.Where("appID", bson.M{"$in": appIDs}), store.TenantAll())
	}
	if err != nil {
		return nil, nil, errors.Wrap(err, "list app models")
	}

	appIDSet := lo.SliceToMap(appIDs, func(id string) (string, struct{}) { return id, struct{}{} })
	byApp := make(map[string]*appmodel.AppModel, len(models))
	var orphanIDs []string
	for i := range models {
		m := models[i]
		byApp[m.AppID] = &m
		if filter.IsEmpty() {
			if _, ok := appIDSet[m.AppID]; !ok {
				orphanIDs = append(orphanIDs, m.AppID)
			}
		}
	}
	slices.Sort(orphanIDs)
	return byApp, orphanIDs, nil
}

func (l *Loader) loadFrameworkDefs(
	ctx context.Context,
	appIDs []string,
) (map[string][]appcfg.AppConfigFileDef, error) {
	byApp := make(map[string][]appcfg.AppConfigFileDef)
	if len(appIDs) == 0 {
		return byApp, nil
	}
	defs, err := l.defStore.List(
		ctx,
		store.Where("appID", bson.M{"$in": appIDs}),
		appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework),
		store.TenantAll(),
	)
	if err != nil {
		return nil, errors.Wrap(err, "list framework config file defs")
	}
	for _, def := range defs {
		byApp[def.AppID] = append(byApp[def.AppID], def)
	}
	for appID := range byApp {
		slices.SortFunc(byApp[appID], func(a, b appcfg.AppConfigFileDef) int {
			return cmp.Compare(a.ID.Hex(), b.ID.Hex())
		})
	}
	return byApp, nil
}

func (l *Loader) loadDefaultFrameworkFiles(
	ctx context.Context,
	appIDs []string,
) (map[string][]appcfg.AppConfigFile, error) {
	byApp := make(map[string][]appcfg.AppConfigFile)
	if len(appIDs) == 0 {
		return byApp, nil
	}
	files, err := l.fileStore.List(
		ctx,
		store.Where("appID", bson.M{"$in": appIDs}),
		store.Where("envName", appcfg.EnvNameDefault),
		store.TenantAll(),
	)
	if err != nil {
		return nil, errors.Wrap(err, "list default app config files")
	}
	for _, f := range files {
		byApp[f.AppID] = append(byApp[f.AppID], f)
	}
	return byApp, nil
}

func normalizeIDs(ids []string) []string {
	filtered := lo.Filter(ids, func(id string, _ int) bool { return id != "" })
	return lo.Uniq(filtered)
}
