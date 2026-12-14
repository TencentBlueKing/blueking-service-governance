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

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/database"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	workloadruntime "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/runtime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// descriptionFlag description flag 名称，用于判断用户是否显式传入该参数
const descriptionFlag = "description"

type upsertRuntimeImageOptions struct {
	srvCfg    string
	imageType string
	image     workloadruntime.Image
}

// NewUpsertRuntimeImageCmd 创建运行时镜像 upsert 命令
// 该命令仅用于平台管理功能补齐前的临时管理操作：
//   - 若指定 type + name 的镜像不存在，则新建记录后触发一次 snapshot 同步；
//   - 若已存在，则跳过创建（按需更新 description），并同样触发一次 snapshot 同步，实现幂等重跑
//
// 示例：
//
//	bkms-server upsert-runtime-image \
//		--srvCfg ./biz_cfg.yaml \
//		--type builder \
//		--name mirrors.example.com/build/go \
//		--description "Go builder image"
//
//	bkms-server upsert-runtime-image \
//		--srvCfg ./biz_cfg.yaml \
//		--type runner \
//		--name mirrors.example.com/runtime/node
//
// 执行完成后会按镜像仓库名刷新 tag 快照，并在标准输出打印新增、移除 tag 数量和同步状态
func NewUpsertRuntimeImageCmd() *cobra.Command {
	// 通过 RunE 向根命令返回错误，退出前先执行任务队列清理
	opts := &upsertRuntimeImageOptions{}
	cmd := &cobra.Command{
		Use:   "upsert-runtime-image",
		Short: "Upsert a runtime image (create or sync) and trigger snapshot synchronization",
		RunE: func(cmd *cobra.Command, _ []string) error {
			// 初始化日志和维护用户上下文，异步任务继承调用身份
			ctx := cmd.Context()
			cfg, err := config.Load(ctx, opts.srvCfg)
			if err != nil {
				return errors.Wrap(err, "load runtime image command config")
			}

			ctx = auth.WithMaintenanceUser(ctx)
			if err = log.InitDefaultLogger(cfg.Logging); err != nil {
				return errors.Wrap(err, "initialize runtime image command logger")
			}

			// 目录和快照共用同一个数据库
			database.InitClient(ctx, cfg.Mongo)

			// 详情同步要入队，命令进程不初始化投递端时 client 为空
			taskq.InitClient(ctx, cfg.Asynq)
			defer taskq.CloseClient(ctx)

			// 统一从这里返回，成功和失败都会关闭客户端
			return opts.upsert(ctx, cmd)
		},
	}

	// 描述可选，重跑时未显式指定则保留原值
	cmd.Flags().StringVar(&opts.srvCfg, "srvCfg", "", "server config file")
	cmd.Flags().StringVar(&opts.imageType, "type", "", "image type: builder or runner")
	cmd.Flags().StringVar(&opts.image.Name, "name", "", "image repository name without tag")
	cmd.Flags().StringVar(&opts.image.Description, descriptionFlag, "", "description")
	_ = cmd.MarkFlagRequired("srvCfg")
	_ = cmd.MarkFlagRequired("type")
	_ = cmd.MarkFlagRequired("name")

	return cmd
}

func (o *upsertRuntimeImageOptions) upsert(ctx context.Context, cmd *cobra.Command) error {
	// 使用相同的目录和快照管理器处理首次创建与幂等重跑
	images := store.Of(database.DB(), workloadruntime.Meta)
	mgr := workloadruntime.NewManager(database.DB())
	image := o.image
	image.Type = workloadruntime.ImageType(o.imageType)

	// 判断是否已存在，决定走新增还是幂等分支
	existing, err := images.Get(ctx, workloadruntime.ByTypeAndName(image.Type, image.Name))
	var result *snapshot.RefreshResult
	switch {
	case err == nil:
		// 已存在：跳过创建，按需更新 description
		_, _ = fmt.Fprintf(
			cmd.OutOrStdout(),
			"runtime image already exists, skip creation and continue sync: type=%s name=%s\n",
			image.Type, image.Name,
		)

		// 仅当用户显式传入了非空 --description 时才更新描述
		if cmd.Flags().Changed(descriptionFlag) && image.Description != "" {
			if err = mgr.UpdateDescription(ctx, existing.ID, image.Description); err != nil {
				return errors.Wrapf(err, "update runtime image %s description", existing.ID)
			}

			_, _ = fmt.Fprintf(
				cmd.OutOrStdout(),
				"updated %s runtime image description: %s -> %q\n",
				image.Type, image.Name, image.Description,
			)
		}

		// 描述未变更时同样触发同步
		result, err = mgr.Sync(ctx, existing.ID)
		if err != nil {
			return errors.Wrapf(err, "sync runtime image %s", existing.ID)
		}

	case errors.Is(err, workloadruntime.ErrRuntimeImageNotFound):
		// 不存在：经 Manager 探活远端仓库后落库、同步快照并初始化排序表
		if _, result, err = mgr.Create(ctx, image.Type, image.Name, image.Description); err != nil {
			return errors.Wrapf(err, "add runtime image %s", image.Name)
		}

		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "added %s runtime image: %s\n", image.Type, image.Name)

	default:
		return errors.Wrapf(err, "check runtime image %s/%s", image.Type, image.Name)
	}

	// 两条路径输出相同格式的同步结果
	_, _ = fmt.Fprintf(
		cmd.OutOrStdout(),
		"synced runtime image tags: status=%s added=%d removed=%d message=%s\n",
		result.Status,
		result.AddedTagCnt,
		result.RemovedTagCnt,
		result.Message,
	)

	return nil
}
