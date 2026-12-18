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
 * either express or implied. See the License for the specific language governing permissions
 * and limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

func TestImageHandler(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Image Handler Suite")
}

var _ = Describe("RefreshAppImages", func() {
	It("reports registry authentication failures as a bad request", func() {
		DeferCleanup(mockey.Mock(perm.ValidateAppByID).Return(nil, nil).Build().UnPatch)
		cause := errors.Wrap(snapshot.ErrRepoAuthRequired, "refresh snapshots")
		DeferCleanup(mockey.Mock((*snapshot.Service).RefreshAppSnapshots).Return(nil, cause).Build().UnPatch)

		router := gin.New()
		router.Use(bkerrs.ErrorHandler(ginutils.GlobalErrorRules...))
		router.POST("/apps/:appID/images/refresh", New(&storereg.Registry{}).RefreshAppImages)
		req := httptest.NewRequest(http.MethodPost, "/apps/demo/images/refresh", nil)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req.WithContext(i18n.WithLang(req.Context(), i18n.LangZH)))

		Expect(resp.Code).To(Equal(http.StatusBadRequest))
		var body bkerrs.GinErrorOutput
		Expect(json.Unmarshal(resp.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Error.Code).To(Equal(bkerrs.ErrCodeInvalidRequest))
		Expect(body.Error.Message).To(Equal("无法访问镜像仓库，请检查仓库账号、密码及镜像拉取权限"))
		Expect(body.Error.Details[0]["code"]).To(Equal(string(bkerrs.ErrDetailCodeImageRepositoryAuthRequired)))
	})
})
