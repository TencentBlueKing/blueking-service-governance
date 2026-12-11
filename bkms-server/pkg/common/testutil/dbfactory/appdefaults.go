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

package dbfactory

import (
	"context"

	"github.com/onsi/gomega"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

// ResourcesRule 创建并持久化一条 workspace 级 resources 规则
func ResourcesRule(
	ctx context.Context, ruleStore *appdefaults.RuleStore, workspaceID string, envTypes ...string,
) *appdefaults.Rule {
	rule := &appdefaults.Rule{
		WorkspaceID: workspaceID,
		ConfigType:  appspec.AppSpecSectionResources,
		EnvTypes:    envTypes,
		Spec: &appspec.AppSpec{
			Resources: &appspec.ResourcesSpec{
				Replicas:       lo.ToPtr(int32(2)),
				CPURequests:    lo.ToPtr("500m"),
				CPULimits:      lo.ToPtr("1"),
				MemoryRequests: lo.ToPtr("1Gi"),
				MemoryLimits:   lo.ToPtr("2Gi"),
			},
		},
	}
	gomega.Expect(ruleStore.Create(ctx, rule)).To(gomega.Succeed())
	return rule
}

// DevModeRule 创建并持久化一条 workspace 级 devMode 规则
func DevModeRule(
	ctx context.Context, ruleStore *appdefaults.RuleStore, workspaceID, envType string, enabled bool,
) *appdefaults.Rule {
	rule := &appdefaults.Rule{
		WorkspaceID: workspaceID,
		ConfigType:  appspec.AppSpecSectionDevMode,
		EnvTypes:    []string{envType},
		Spec: &appspec.AppSpec{
			DevMode: &appspec.DevModeSpec{Enabled: lo.ToPtr(enabled)},
		},
	}
	gomega.Expect(ruleStore.Create(ctx, rule)).To(gomega.Succeed())
	return rule
}

// TkeRouteEniRule 创建并持久化一条 workspace 级 tkeRouteEni 规则
func TkeRouteEniRule(
	ctx context.Context, ruleStore *appdefaults.RuleStore, workspaceID string, enabled bool, envTypes ...string,
) *appdefaults.Rule {
	rule := &appdefaults.Rule{
		WorkspaceID: workspaceID,
		ConfigType:  appspec.AppSpecSectionTkeRouteEni,
		EnvTypes:    envTypes,
		Spec: &appspec.AppSpec{
			TkeRouteEni: &appspec.TkeRouteEniSpec{Enabled: lo.ToPtr(enabled)},
		},
	}
	gomega.Expect(ruleStore.Create(ctx, rule)).To(gomega.Succeed())
	return rule
}
