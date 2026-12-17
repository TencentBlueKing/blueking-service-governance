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

package runtime

import (
	"cmp"
	"context"
	"slices"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// ImageUsage 平台管理员可见的基础镜像引用，同一应用的多份构建配置合并展示
type ImageUsage struct {
	WorkspaceID    string   `json:"workspaceID"`
	WorkspaceName  string   `json:"workspaceName"`
	AppID          string   `json:"appID"`
	AppName        string   `json:"appName"`
	AppDisplayName string   `json:"appDisplayName"`
	AppCreator     string   `json:"appCreator"`
	ConfigNames    []string `json:"configNames"`
}

// ListUsages 按 Image 查询各租户引用它的 BuildConfig，批量补齐 Application 和 Workspace
func (m *Manager) ListUsages(ctx context.Context, imageID string) ([]ImageUsage, error) {
	// 由目录决定镜像类型和仓库名，筛选口径与确认删除时一致
	img, err := m.images.GetByID(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "get runtime image %s for usage lookup", imageID)
	}

	filter, err := img.buildReferenceFilter()
	if err != nil {
		return nil, errors.Wrapf(err, "build usage filter for image %s", imageID)
	}

	// 在数据库按应用聚合，只返回命中的配置名，不取构建参数或镜像凭据
	type appConfigs struct {
		AppID string   `bson:"_id"`
		Names []string `bson:"names"`
	}
	refs, err := store.Aggregate[appConfigs](ctx, store.Of(m.db, imagebuild.BuildConfigMeta), mongo.Pipeline{
		{{Key: "$group", Value: bson.M{"_id": "$appID", "names": bson.M{"$addToSet": "$name"}}}},
	}, store.TenantAll(), filter)
	if err != nil {
		return nil, errors.Wrapf(err, "group build configs referencing image %s", imageID)
	}

	if len(refs) == 0 {
		return []ImageUsage{}, nil
	}

	// 仅查询引用方；即使关联应用已经缺失，也保留 ID 和配置名，避免把残留引用当作可删除
	appIDs := lo.Map(refs, func(ref appConfigs, _ int) string { return ref.AppID })
	apps, err := store.Of(m.db, bkmsapp.AppMeta).List(ctx, store.TenantAll(),
		store.Where("id", bson.M{"$in": appIDs}),
		store.SelectFields("id", "name", "displayName", "creator", "workspaceID"))
	if err != nil {
		return nil, errors.Wrapf(err, "list applications referencing image %s", imageID)
	}

	// 应用 ID 和空间 ID 均全局唯一，按 ID 批量关联，不逐项查库
	byID := lo.KeyBy(apps, func(app bkmsapp.Application) string { return app.ID })
	spaces, err := m.loadWorkspaceNames(ctx, apps)
	if err != nil {
		return nil, errors.Wrapf(err, "load workspaces referencing image %s", imageID)
	}

	// 聚合不保证结果顺序，列表和复制清单均按空间、应用、配置名稳定展示
	items := lo.Map(refs, func(ref appConfigs, _ int) ImageUsage {
		app := byID[ref.AppID]
		slices.Sort(ref.Names)
		return ImageUsage{
			WorkspaceID: app.WorkspaceID, WorkspaceName: spaces[app.WorkspaceID],
			AppID: ref.AppID, AppName: app.Name, AppDisplayName: app.DisplayName,
			AppCreator: app.Creator, ConfigNames: ref.Names,
		}
	})
	slices.SortFunc(items, func(a, b ImageUsage) int {
		return cmp.Or(cmp.Compare(a.WorkspaceID, b.WorkspaceID), cmp.Compare(a.AppName, b.AppName),
			cmp.Compare(a.AppID, b.AppID))
	})

	return items, nil
}

func (m *Manager) loadWorkspaceNames(ctx context.Context, apps []bkmsapp.Application) (map[string]string, error) {
	// 关联应用全部缺失时无需再查空间
	if len(apps) == 0 {
		return nil, nil
	}

	// 同一空间可能有多个应用，仅查询一次展示信息
	ids := lo.Map(apps, func(app bkmsapp.Application, _ int) string { return app.WorkspaceID })
	spaces, err := store.Of(m.db, workspace.Meta).List(ctx, store.TenantAll(),
		store.Where("id", bson.M{"$in": lo.Uniq(ids)}), store.SelectFields("id", "displayName"))
	if err != nil {
		return nil, errors.Wrap(err, "list workspace names for runtime image usages")
	}

	return lo.SliceToMap(spaces, func(ws workspace.Workspace) (string, string) { return ws.ID, ws.DisplayName }), nil
}
