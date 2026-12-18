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

package serializer_test

import (
	"encoding/json"

	"github.com/gin-gonic/gin/binding"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/serializer"
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/validators"
)

var _ = Describe("Cross env deploy serializers", func() {
	It("counts successes and failures and keeps the result order", func() {
		envErr := &bkerrs.GinError{
			Code:    bkerrs.ErrCodeInvalidRequest,
			Message: "batch release is in progress",
			System:  bkerrs.SystemName,
			Module:  bkerrs.ModuleName,
			Details: []map[string]any{{"code": "INVALID_REQUEST", "message": "check env stag: in progress"}},
		}
		output := new(serializer.CrossEnvDeployOutputObj).FromResults([]*serializer.CrossEnvDeployEnvResult{
			{EnvName: "prod", Success: true, DeployID: "deploy-1", ImageTag: "v2"},
			{EnvName: "stag", Error: envErr},
			{EnvName: "test", Success: true, DeployID: "deploy-2", ImageTag: "v1"},
		})

		payload, err := json.Marshal(serializer.CreateCrossEnvDeployOutput{Data: output})
		Expect(err).NotTo(HaveOccurred())
		Expect(payload).To(MatchJSON(`{"data": {
			"successCount": 2,
			"failedCount": 1,
			"results": [
				{"envName": "prod", "success": true, "deployID": "deploy-1", "imageTag": "v2", "error": null},
				{"envName": "stag", "success": false, "deployID": "", "imageTag": "", "error": {
					"code": "INVALID_REQUEST",
					"message": "batch release is in progress",
					"system": "bkms",
					"module": "bkms-server",
					"details": [{"code": "INVALID_REQUEST", "message": "check env stag: in progress"}]
				}},
				{"envName": "test", "success": true, "deployID": "deploy-2", "imageTag": "v1", "error": null}
			]
		}}`))
	})

	DescribeTable("validates the cross env deploy check input",
		func(input serializer.CheckCrossEnvDeployInput, wantErr string) {
			err := binding.Validator.ValidateStruct(input)
			if wantErr == "" {
				Expect(err).NotTo(HaveOccurred())
				return
			}
			Expect(err).To(MatchError(ContainSubstring(wantErr)))
		},
		Entry("valid", serializer.CheckCrossEnvDeployInput{
			UpdateContent: crossenv.UpdateModeImage, EnvNames: []string{"prod", "test"},
		}, ""),
		Entry("unknown update content", serializer.CheckCrossEnvDeployInput{
			UpdateContent: "all", EnvNames: []string{"prod"},
		}, "oneof"),
		Entry("no env names", serializer.CheckCrossEnvDeployInput{
			UpdateContent: crossenv.UpdateModeFull, EnvNames: []string{},
		}, "min"),
		Entry("empty env name", serializer.CheckCrossEnvDeployInput{
			UpdateContent: crossenv.UpdateModeFull, EnvNames: []string{""},
		}, "required"),
		Entry("invalid env name", serializer.CheckCrossEnvDeployInput{
			UpdateContent: crossenv.UpdateModeFull, EnvNames: []string{"prod/1"},
		}, "uri_slug"),
	)

	It("renders check results in request order", func() {
		payload, err := json.Marshal(serializer.CheckCrossEnvDeployOutput{
			Data: serializer.CrossEnvDeployCheckOutputObj{Results: []*serializer.CrossEnvDeployCheckEnvResult{
				{EnvName: "prod", Deployable: true, ImageTag: "v1"},
				{EnvName: "stag", Error: &bkerrs.GinError{
					Code:    bkerrs.ErrCodeInvalidRequest,
					Message: "only deployed environments support this update method",
					System:  bkerrs.SystemName,
					Module:  bkerrs.ModuleName,
				}},
			}},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(payload).To(MatchJSON(`{"data": {"results": [
			{"envName": "prod", "deployable": true, "imageTag": "v1", "error": null},
			{"envName": "stag", "deployable": false, "imageTag": "", "error": {
				"code": "INVALID_REQUEST",
				"message": "only deployed environments support this update method",
				"system": "bkms",
				"module": "bkms-server",
				"details": null
			}}
		]}}`))
	})
})
