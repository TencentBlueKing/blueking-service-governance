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

package ginutils

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
)

// BindJSON binds a JSON request body and converts binding errors to bkms errors.
func BindJSON(c *gin.Context, obj any) error {
	if err := c.ShouldBindJSON(obj); err != nil {
		return bindErr(err, obj, "json", "bind json request")
	}
	return nil
}

// BindURI binds URI path parameters and converts binding errors to bkms errors.
func BindURI(c *gin.Context, obj any) error {
	if err := c.ShouldBindUri(obj); err != nil {
		return bindErr(err, obj, "uri", "bind uri request")
	}
	return nil
}

// BindQuery binds query parameters and converts binding errors to bkms errors.
func BindQuery(c *gin.Context, obj any) error {
	if err := c.ShouldBindQuery(obj); err != nil {
		return bindErr(err, obj, "form", "bind query request")
	}
	return nil
}

// BindURIJSON binds both URI path parameters and JSON request body, and converts binding
// errors to bkms errors.
func BindURIJSON(c *gin.Context, uriObj, jsonObj any) error {
	if err := BindURI(c, uriObj); err != nil {
		return err
	}
	if err := BindJSON(c, jsonObj); err != nil {
		return err
	}
	return nil
}

// BindURIQuery binds both URI path parameters and query parameters, and converts binding
// errors to bkms errors.
func BindURIQuery(c *gin.Context, uriObj, queryObj any) error {
	if err := BindURI(c, uriObj); err != nil {
		return err
	}
	if err := BindQuery(c, queryObj); err != nil {
		return err
	}
	return nil
}

// bindErr 把绑定错误转换为参数错误。校验失败、JSON 类型不符时文案指明第一个出错的字段，每个出错字段各占一条详情；
// 其余错误（如 JSON 语法错误、路径参数类型不符）无法定位字段，使用错误码的默认文案。
// tag 为本次绑定读取的结构体标签，由 gin 的绑定方式决定：JSON 为 json，路径参数为 uri，查询参数为 form
func bindErr(cause error, obj any, tag, action string) error {
	err := errors.Wrap(cause, action)
	var validationErrs validator.ValidationErrors
	if errors.As(err, &validationErrs) && len(validationErrs) > 0 {
		details := make([]bkerrs.Detail, 0, len(validationErrs))
		for _, fe := range validationErrs {
			details = append(details, bkerrs.NewDetail(
				bkerrs.ErrDetailCodeInvalidField, fieldPath(obj, fe.StructNamespace(), tag)+": "+validationRule(fe),
			))
		}
		first := validationErrs[0]
		return bkerrs.Wrapf(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid parameter %s: failed on %s"),
			fieldPath(obj, first.StructNamespace(), tag), validationRule(first)).SetDetails(details...)
	}

	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) && typeErr.Field != "" && typeErr.Type != nil {
		return bkerrs.Wrapf(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("parameter %s should be of type %s"),
			typeErr.Field, typeErr.Type.String()).
			SetDetails(bkerrs.NewDetail(bkerrs.ErrDetailCodeInvalidField, typeErr.Field+": type="+typeErr.Type.String()))
	}

	return bkerrs.Wrap(cause, bkerrs.ErrCodeInvalidArgument, action)
}

// validationRule 返回校验规则，如 required、min=1
func validationRule(fe validator.FieldError) string {
	if fe.Param() == "" {
		return fe.Tag()
	}
	return fe.Tag() + "=" + fe.Param()
}

// fieldPath 把 validator 给出的 Go 字段路径（如 createReq.Items[0].Port）转换为请求中的字段名（如 items[0].port）。
// 没有标签的字段沿用 Go 字段名，未带标签的嵌入结构体与 JSON 一样展开；无法解析的部分保留原样
func fieldPath(obj any, structNamespace, tag string) string {
	segments := strings.Split(structNamespace, ".")
	if len(segments) > 1 {
		// 第一段为根结构体的类型名
		segments = segments[1:]
	}

	t := reflect.TypeOf(obj)
	names := make([]string, 0, len(segments))
	for _, seg := range segments {
		name, index := seg, ""
		if i := strings.IndexByte(seg, '['); i >= 0 {
			name, index = seg[:i], seg[i:]
		}

		t = indirect(t)
		if t == nil || t.Kind() != reflect.Struct {
			names, t = append(names, seg), nil
			continue
		}
		field, ok := t.FieldByName(name)
		if !ok {
			names, t = append(names, seg), nil
			continue
		}
		if fieldName := tagName(field, tag); fieldName != "" || index != "" {
			names = append(names, fieldName+index)
		}
		t = field.Type
		for range strings.Count(index, "[") {
			if t = indirect(t); t != nil &&
				(t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map) {
				t = t.Elem()
			}
		}
	}
	return strings.Join(names, ".")
}

// tagName 返回字段在请求中的名字；未带标签的嵌入结构体返回空串，表示其字段直接展开到上一层
func tagName(field reflect.StructField, tag string) string {
	name, _, _ := strings.Cut(field.Tag.Get(tag), ",")
	if name == "-" {
		name = ""
	}
	if name == "" && !field.Anonymous {
		return field.Name
	}
	return name
}

func indirect(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}
