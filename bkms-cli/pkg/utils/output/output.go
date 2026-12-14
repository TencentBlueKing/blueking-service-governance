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

// Package output 提供输出格式定义和工具函数
package output

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/itchyny/gojq"
	"github.com/pkg/errors"
	"gopkg.in/yaml.v3"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
)

// Format 定义支持的数据序列化输出格式
type Format string

const (
	// FormatDefault 默认输出格式
	FormatDefault Format = ""
	// FormatJson JSON 输出格式
	FormatJson Format = "json"
	// FormatYaml YAML 输出格式
	FormatYaml Format = "yaml"
	// FormatTable 表格输出格式
	FormatTable Format = "table"

	// FormatJq jq 表达式输出格式，格式为 jq=<...>
	FormatJq Format = "jq"
)

const (
	// FlagUsage 通用输出格式参数说明。
	FlagUsage = "output format: json, yaml, table, jq=<expr>"
)

type formatKind string

const (
	// 简单格式，比如 YAML、Json 等
	simpleFormat formatKind = "simple"
	// 可自定义的格式，比如 jq=<...> 等
	customizableFormat formatKind = "customizable"
)

type parsedFormat struct {
	kind       formatKind
	formatType Format
	value      string
}

type formatter interface {
	Format(ctx context.Context, data any) (string, error)
}

// ValidateFormat 在执行有副作用的操作前校验输出格式及 JQ 表达式。
// 只进行静态解析和编译，不执行表达式；依赖实际数据的运行时错误由 FormatData 返回。
func ValidateFormat(format string) error {
	parsed, err := parseFormat(format)
	if err != nil {
		return clierr.Usage(err)
	}
	if parsed.formatType != FormatJq {
		return nil
	}
	if strings.TrimSpace(parsed.value) == "" {
		return clierr.Usagef("jq expression cannot be empty")
	}
	query, err := gojq.Parse(parsed.value)
	if err != nil {
		return clierr.Usage(errors.Wrap(err, "parse jq expression"))
	}
	if _, err = gojq.Compile(query); err != nil {
		return clierr.Usage(errors.Wrap(err, "compile jq expression"))
	}
	return nil
}

// FormatData 智能格式化数据，格式缺省时，将根据数据类型自动选择表格或 JSON 格式。
func FormatData(ctx context.Context, data any, format string) (string, error) {
	parsed, err := parseFormat(format)
	if err != nil {
		return "", clierr.Usage(err)
	}

	selectedFormatter, err := resolveFormatter(data, parsed)
	if err != nil {
		return "", err
	}
	return selectedFormatter.Format(ctx, data)
}

// parseFormat 解析用户提供的 format 字符串并输出解析后的结果，如果格式非法时会报错。
func parseFormat(format string) (parsedFormat, error) {
	format = strings.TrimSpace(format)

	if name, value, ok := strings.Cut(format, "="); ok {
		name = strings.TrimSpace(name)
		if name == "" {
			return parsedFormat{}, errors.Errorf("output format type cannot be empty")
		}
		if Format(name) != FormatJq {
			return parsedFormat{}, errors.Errorf("unsupported customizable output format: %s", name)
		}
		return parsedFormat{
			kind:       customizableFormat,
			formatType: Format(name),
			value:      value,
		}, nil
	}

	switch Format(format) {
	case FormatDefault, FormatJson, FormatYaml, FormatTable:
		return parsedFormat{kind: simpleFormat, formatType: Format(format)}, nil
	default:
		return parsedFormat{}, errors.Errorf("unsupported output format: %s", format)
	}
}

// 根据解析后的 format 对象构建对应的 formatter 对象。
func resolveFormatter(data any, format parsedFormat) (formatter, error) {
	switch format.kind {
	case simpleFormat:
		switch format.formatType {
		case FormatJson:
			return jsonFormatter{}, nil
		case FormatYaml:
			return yamlFormatter{}, nil
		case FormatTable:
			return tableFormatter{}, nil
		case FormatDefault:
			// TODO: 根据数据类型自动在两种输出格式之间切换是否合理？是否应该调整？
			return inferDefaultFormatter(data), nil
		default:
			return nil, errors.Errorf("unsupported output format: %s", format.formatType)
		}
	case customizableFormat:
		switch format.formatType {
		case FormatJq:
			return jqFormatter{expr: format.value}, nil
		default:
			return nil, errors.Errorf("unsupported customizable output format: %s", format.formatType)
		}
	default:
		return nil, errors.Errorf("unsupported output format kind: %s", format.kind)
	}
}

// inferDefaultFormatter 在用户未指定 --output 时选择默认 formatter。
// 列表默认使用表格展示，单个对象默认使用 YAML 展示，以保持原有 CLI 输出习惯。
func inferDefaultFormatter(data any) formatter {
	if data == nil {
		return yamlFormatter{}
	}

	v := reflect.ValueOf(data)
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
		return tableFormatter{}
	}
	return yamlFormatter{}
}

// jsonFormatter 将数据输出为 JSON 字符串。
type jsonFormatter struct{}

func (f jsonFormatter) Format(_ context.Context, data any) (string, error) {
	jsonBytes, err := json.Marshal(data)
	if err != nil {
		return "", errors.Wrap(err, "marshal json output")
	}
	return string(jsonBytes), nil
}

// yamlFormatter 将数据输出为 YAML 字符串。
//
// 先按 json tag 序列化为 JSON，再转换为 YAML，保证 YAML 与 JSON 输出的字段名、omitempty
// 行为完全一致。不直接使用 yaml.Marshal：大多数响应结构只声明了 json tag，yaml 库会退化为
// 小写的 Go 字段名（如 initialdelayseconds），导致字段名与 JSON 输出、服务端接口都对不上。
type yamlFormatter struct{}

func (f yamlFormatter) Format(_ context.Context, data any) (string, error) {
	if data == nil {
		return "null", nil
	}
	jsonBytes, err := json.Marshal(data)
	if err != nil {
		return "", errors.Wrap(err, "marshal json for yaml output")
	}
	yamlBytes, err := jsonToYAML(jsonBytes)
	if err != nil {
		return "", errors.Wrap(err, "marshal yaml output")
	}
	return string(yamlBytes), nil
}

// jsonToYAML 将 JSON 转换为 YAML，保留对象键的原始顺序。
// JSON 是合法的 YAML，解析为 yaml.Node 后清除 flow / 引号样式，交由编码器按块样式重新输出。
func jsonToYAML(jsonBytes []byte) ([]byte, error) {
	var node yaml.Node
	if err := yaml.Unmarshal(jsonBytes, &node); err != nil {
		return nil, err
	}
	resetYAMLStyle(&node)

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&node); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// resetYAMLStyle 递归清除节点样式。标量节点保留 Tag，编码器会在必要时自动加引号
// （例如字符串 "45" 仍输出为 "45"，不会变成整数）。
func resetYAMLStyle(node *yaml.Node) {
	node.Style = 0
	for _, child := range node.Content {
		resetYAMLStyle(child)
	}
}

// jqFormatter 使用 jq 表达式从数据中提取并格式化输出。
type jqFormatter struct {
	expr string
}

func (f jqFormatter) Format(ctx context.Context, data any) (string, error) {
	if strings.TrimSpace(f.expr) == "" {
		return "", clierr.Usagef("jq expression cannot be empty")
	}
	input, err := f.toInput(data)
	if err != nil {
		return "", errors.Wrap(err, "prepare jq input")
	}

	query, err := gojq.Parse(f.expr)
	if err != nil {
		return "", clierr.Usage(errors.Wrap(err, "parse jq expression"))
	}

	iter := query.RunWithContext(ctx, input)
	outputs := make([]string, 0)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			if haltErr, ok := err.(*gojq.HaltError); ok && haltErr.Value() == nil {
				break
			}
			return "", errors.Wrap(err, "run jq expression")
		}

		rendered, err := f.renderValue(v)
		if err != nil {
			return "", errors.Wrap(err, "render jq output")
		}
		outputs = append(outputs, rendered)
	}
	return strings.Join(outputs, "\n"), nil
}

// toInput converts custom Go structs to JSON-compatible values required by gojq.
func (f jqFormatter) toInput(data any) (any, error) {
	jsonBytes, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(jsonBytes))
	decoder.UseNumber()
	var input any
	if err := decoder.Decode(&input); err != nil {
		return nil, err
	}
	return input, nil
}

func (f jqFormatter) renderValue(v any) (string, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}

	renderedBytes, err := gojq.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(renderedBytes), nil
}
