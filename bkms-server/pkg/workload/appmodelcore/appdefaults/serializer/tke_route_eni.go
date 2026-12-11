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

package serializer

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

// TkeRouteEniSpecInput is the configurable part of a tke-route-eni section.
type TkeRouteEniSpecInput struct {
	Enabled *bool `json:"enabled" binding:"required"`
}

func (input *TkeRouteEniSpecInput) toModel() *appspec.TkeRouteEniSpec {
	if input == nil {
		return nil
	}
	return &appspec.TkeRouteEniSpec{Enabled: input.Enabled}
}

// TkeRouteEniRuleInput is the create and replace body for a tke-route-eni rule.
type TkeRouteEniRuleInput struct {
	EnvTypes []string              `json:"envTypes" binding:"required,min=1,dive,required"`
	Spec     *TkeRouteEniSpecInput `json:"spec" binding:"required"`
}

// ToModel converts the input to a tke-route-eni rule definition.
func (input TkeRouteEniRuleInput) ToModel() appdefaults.RuleDefinition {
	return appdefaults.RuleDefinition{
		EnvTypes: input.EnvTypes,
		Spec:     &appspec.AppSpec{TkeRouteEni: input.Spec.toModel()},
	}
}

// TkeRouteEniSpecOutput is the configurable part of a tke-route-eni section.
type TkeRouteEniSpecOutput struct {
	Enabled bool `json:"enabled"`
}

// TkeRouteEniRuleOutputObj is one tke-route-eni rule.
type TkeRouteEniRuleOutputObj struct {
	RuleOutputFields
	Spec *TkeRouteEniSpecOutput `json:"spec"`
}

// FromModel fills a tke-route-eni rule response.
func (output *TkeRouteEniRuleOutputObj) FromModel(rule appdefaults.Rule) *TkeRouteEniRuleOutputObj {
	output.fromModel(rule)
	output.Spec = &TkeRouteEniSpecOutput{}
	if rule.Spec != nil && rule.Spec.TkeRouteEni != nil && rule.Spec.TkeRouteEni.Enabled != nil {
		output.Spec.Enabled = *rule.Spec.TkeRouteEni.Enabled
	}
	return output
}

// ListTkeRouteEniRulesOutput is the list response for tke-route-eni rules.
type ListTkeRouteEniRulesOutput struct {
	Data []*TkeRouteEniRuleOutputObj `json:"data"`
}

// TkeRouteEniRuleOutput is the create and update response for a tke-route-eni rule.
type TkeRouteEniRuleOutput struct {
	Data *TkeRouteEniRuleOutputObj `json:"data"`
}
