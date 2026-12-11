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

package appmodeldeploypoll

import (
	"context"
	"time"

	"github.com/hibiken/asynq"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
)

// Enqueue 部署记录创建后投递首个轮询 tick，由轮询任务推进记录状态，并在终态记录部署的操作记录。
// 工作负载已下发、部署记录已创建，投递不受请求取消影响；投递失败时记录无任务推进，
// 将其标记为轮询中断，避免一直停留在部署中。
//
// 涉及的模型：app_model_deploy_records
func Enqueue(
	ctx context.Context,
	db *mongo.Database,
	app *bkmsapp.Application,
	envName, trafficLaneName, deployID string,
) error {
	ctx = context.WithoutCancel(ctx)
	err := taskq.Enqueue(
		ctx,
		Task.NewTask(Args{
			WorkspaceID:     app.WorkspaceID,
			AppID:           app.ID,
			EnvName:         envName,
			TrafficLaneName: trafficLaneName,
			DeployID:        deployID,
		}),
		asynq.ProcessIn(PollingInterval()),
	)
	if err != nil {
		markPollingBroken(ctx, db, app.ID, deployID, err)
		return errors.Wrapf(err, "enqueue polling deploy %s status task", deployID)
	}
	return nil
}

// markPollingBroken 将投递首个轮询 tick 失败的部署记录标记为轮询中断；标记失败只记录日志
func markPollingBroken(ctx context.Context, db *mongo.Database, appID, deployID string, enqueueErr error) {
	record, err := appmodeldeploy.GetRecord(ctx, db, appID, deployID)
	if err != nil {
		log.Errorf(ctx, "mark deploy %s polling broken: get deploy record: %v", deployID, err)
		return
	}
	timeNow := time.Now()
	record.Status = appmodeldeploy.StatusPollingBroken
	record.Message = "enqueue polling deploy status task failed: " + enqueueErr.Error()
	record.EndedAt = timeNow
	record.UpdatedAt = timeNow
	if err = appmodeldeploy.UpdateRecord(ctx, db, record); err != nil {
		log.Errorf(ctx, "mark deploy %s polling broken: update deploy record: %v", deployID, err)
	}
}
