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

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
)

// ErrBranchCheckUnsupported 应用类型不支持检查构建来源的默认分支。
var ErrBranchCheckUnsupported = errors.New("application type does not support build source branch checks")

// BranchCheckResult 单份构建配置的默认分支在目标仓库中的检查结果。
type BranchCheckResult struct {
	ConfigID      bson.ObjectID
	ConfigName    string
	DefaultBranch string
	BranchExists  bool
}

// CheckBuildSourceBranches 按需登记目标仓库并检查各配置的默认分支，不修改应用来源和配置。
func CheckBuildSourceBranches(
	ctx context.Context, db *mongo.Database, app *bkmsapp.Application, repo *imagebuild.CodeRepo,
) ([]BranchCheckResult, error) {
	if appruntime.IsHelmBasedType(app.Type) {
		return nil, errors.Wrapf(ErrBranchCheckUnsupported, "app %s", app.ID)
	}
	configs, err := imagebuild.ListAppBuildConfigs(ctx, db, app.ID)
	if err != nil {
		return nil, errors.Wrapf(err, "list app %s build configs", app.ID)
	}
	results := make([]BranchCheckResult, 0, len(configs))
	branches := make([]string, 0, len(configs))
	for _, cfg := range configs {
		if cfg.SourceType != imagebuild.SourceTypeCodeRepository || cfg.CodeRepo == nil {
			continue
		}
		branches = append(branches, cfg.CodeRepo.DefaultBranch)
		results = append(results, BranchCheckResult{
			ConfigID: cfg.ConfigID, ConfigName: cfg.ConfigName, DefaultBranch: cfg.CodeRepo.DefaultBranch,
		})
	}

	// 从流水线等其他来源切换时没有旧分支，仍需登记 OAuth 仓库供后续选择分支。
	found, err := coderepo.CheckBranches(ctx, db, repo.ToSaveSpec(app.WorkspaceID), branches)
	if err != nil {
		return nil, errors.Wrapf(err, "check target repository branches for app %s", app.ID)
	}
	for i := range results {
		results[i].BranchExists = found[results[i].DefaultBranch]
	}
	return results, nil
}
