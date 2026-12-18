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

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cobra"
	"go.mongodb.org/mongo-driver/v2/mongo"

	buildimage "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/database"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// NewBackfillImageSnapshotBuildConfigsCmd 创建构建配置关联发布后的镜像快照回填命令。
func NewBackfillImageSnapshotBuildConfigsCmd() *cobra.Command {
	var srvCfg string

	cmd := &cobra.Command{
		Use:   "backfill_image_snapshot_build_configs",
		Short: "回填镜像快照上的构建配置标识",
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
			return runBackfillImageSnapshotBuildConfigs(ctx, database.Client().Database(database.Name()))
		},
	}

	cmd.Flags().StringVar(&srvCfg, "srvCfg", "", "server config file")
	_ = cmd.MarkFlagRequired("srvCfg")
	return cmd
}

func runBackfillImageSnapshotBuildConfigs(ctx context.Context, db *mongo.Database) error {
	apps, err := store.Of(db, bkmsapp.AppMeta).List(ctx, store.TenantAll())
	if err != nil {
		return errors.Wrap(err, "list applications")
	}

	records := store.Of(db, buildimage.RecordMeta)
	snapshots := store.Of(db, snapshot.ImageMeta)
	for _, app := range apps {
		tenantCtx := store.ScopeToTenant(ctx, app.TenantID)

		cfg, err := buildimage.GetAppBuildConfig(tenantCtx, db, app.ID)
		if errors.Is(err, buildimage.ErrConfigNotFound) {
			continue
		}
		if err != nil {
			return errors.Wrapf(err, "get app %s build config", app.ID)
		}

		repoInfo, err := buildimage.ResolveImageRepoInfo(tenantCtx, db, cfg, app.WorkspaceID, app.Name)
		if err != nil {
			return errors.Wrapf(err, "resolve image repo info for app %s", app.ID)
		}
		repoKey := snapshot.GenerateRepoKey(repoInfo.RepoName, repoInfo.Username, repoInfo.Password)

		imageList, err := snapshots.List(ctx, snapshot.InRepo(repoKey))
		if err != nil {
			return errors.Wrapf(err, "list snapshots of app %s", app.ID)
		}

		digestByTag := lo.SliceToMap(
			lo.Filter(imageList, func(img snapshot.Image, _ int) bool { return img.Digest != "" }),
			func(img snapshot.Image) (string, string) { return img.Tag, img.Digest },
		)
		if len(digestByTag) == 0 {
			continue
		}

		matched, err := buildimage.LatestSucceededRecordsByImages(tenantCtx, records, app.ID, digestByTag)
		if err != nil {
			return errors.Wrapf(err, "match succeeded build records of app %s", app.ID)
		}

		for _, img := range imageList {
			record, ok := matched[img.Tag]
			if !ok || record.BuildConfigID == nil {
				continue
			}
			if img.BuildConfigID != nil && *img.BuildConfigID == *record.BuildConfigID {
				continue
			}
			if err := snapshots.Update(
				ctx,
				&snapshot.Image{BuildConfigID: record.BuildConfigID},
				store.UpdateSelected("buildConfigID"),
				snapshot.ByRepoTag(repoKey, img.Tag),
			); err != nil {
				return errors.Wrapf(err, "update snapshot build config of app %s tag %s", app.ID, img.Tag)
			}
		}
	}

	return nil
}
