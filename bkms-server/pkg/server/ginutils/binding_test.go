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

package ginutils_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
)

type bindItem struct {
	Port int `json:"port" binding:"min=1"`
}

type bindBase struct {
	Owner string `json:"owner" binding:"required"`
}

type bindBody struct {
	bindBase
	Name  string     `json:"name,omitempty" binding:"required"`
	Items []bindItem `json:"items" binding:"dive"`
	Note  string     `binding:"max=3"`
}

type bindURI struct {
	ID int64 `uri:"id" binding:"required,gt=0"`
}

var _ = Describe("Bind", func() {
	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
	})

	request := func(id, body, lang string) bkerrs.GinError {
		router := gin.New()
		router.Use(i18n.Middleware(), bkerrs.ErrorHandler())
		router.POST("/items/:id", func(c *gin.Context) {
			var uri bindURI
			var b bindBody
			if err := ginutils.BindURIJSON(c, &uri, &b); err != nil {
				bkerrs.AbortWithErr(c, err)
				return
			}
			ginutils.OK(c, nil)
		})

		req := httptest.NewRequest(http.MethodPost, "/items/"+id, strings.NewReader(body))
		if lang != "" {
			req.AddCookie(&http.Cookie{Name: i18n.LangCookieName, Value: lang})
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		Expect(rec.Code).To(Equal(http.StatusBadRequest))
		var out bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		Expect(out.Error.Code).To(Equal(bkerrs.ErrCodeInvalidArgument))
		return out.Error
	}

	detailMessages := func(e bkerrs.GinError) []any {
		var messages []any
		for _, d := range e.Details {
			if d["code"] == string(bkerrs.ErrDetailCodeInvalidField) {
				messages = append(messages, d["message"])
			}
		}
		return messages
	}

	It("should name the first invalid field and list every invalid field in details", func() {
		e := request("1", `{"items": [{"port": 0}], "Note": "long"}`, "zh")

		Expect(e.Message).To(Equal("参数 owner 不符合校验规则：required"))
		Expect(detailMessages(e)).To(Equal([]any{
			"owner: required", "name: required", "items[0].port: min=1", "Note: max=3",
		}))
		Expect(e.Details[len(e.Details)-1]["message"]).To(ContainSubstring("bind json request"))
	})

	It("should respond in English without a language", func() {
		e := request("1", `{"name": "n", "items": []}`, "")

		Expect(e.Message).To(Equal("invalid parameter owner: failed on required"))
	})

	It("should name the field with a mismatched JSON type", func() {
		e := request("1", `{"owner": "o", "name": "n", "items": [{"port": "x"}]}`, "zh")

		Expect(e.Message).To(Equal("参数 items.port 类型错误，应为 int"))
		Expect(detailMessages(e)).To(Equal([]any{"items.port: type=int"}))
	})

	It("should name the invalid uri parameter", func() {
		e := request("-1", `{}`, "zh")

		Expect(e.Message).To(Equal("参数 id 不符合校验规则：gt=0"))
	})

	DescribeTable("should fall back to the generic message with the error chain when the field cannot be located",
		func(id, body, context string) {
			e := request(id, body, "zh")

			Expect(e.Message).To(HavePrefix("请求参数不合法：" + context))
			Expect(detailMessages(e)).To(BeEmpty())
			Expect(e.Details[len(e.Details)-1]["message"]).To(ContainSubstring(context))
		},
		Entry("malformed json", "1", `{`, "bind json request"),
		Entry("uri parameter with a mismatched type", "abc", `{}`, "bind uri request"),
	)
})
