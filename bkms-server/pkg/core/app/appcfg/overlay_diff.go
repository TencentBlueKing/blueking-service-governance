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

package appcfg

import (
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pkg/errors"
	"github.com/spf13/cast"
	"gopkg.in/yaml.v3"
)

// OverlayChangeOp 描述 YAML 路径上的变更类型。
// 比较对象始终是「base」与「合并后的完整内容（compiled）」，不是 overlay 原文。
type OverlayChangeOp string

const (
	// OverlayChangeOpAdded 表示该路径只在合并结果中存在（相对 base 是新增）。
	OverlayChangeOpAdded OverlayChangeOp = "added"
	// OverlayChangeOpChanged 表示该路径在 base 与合并结果中都存在，但值不同。
	OverlayChangeOpChanged OverlayChangeOp = "changed"
	// OverlayChangeOpRemoved 表示该路径只在 base 中存在（合并后被删掉了）。
	OverlayChangeOpRemoved OverlayChangeOp = "removed"
)

// OverlayChange 是一条结构化差异，供前端在「完整 values」视图中高亮。
//
// Path 编码规则：
//   - 简单标识符 key（[A-Za-z_][A-Za-z0-9_]*）用点号连接，例如 image.tag；
//   - 含 . / [ / ] / " / \ 或非标识符的 key 用引号包裹，例如
//     annotations["nginx.ingress.kubernetes.io/rewrite-target"]；
//   - 数组下标用 [i]，例如 env[0].name；
//   - 根节点占位符为 "$"；字面量 key "$" 编码为 ["$"]，二者不冲突。
//
// StartLine / EndLine 是合并结果中的 1-based 行号（闭区间），只对 added / changed 有意义；
// removed 在合并结果里已经不存在，行号保持 0。
type OverlayChange struct {
	Path      string
	Op        OverlayChangeOp
	StartLine int
	EndLine   int
}

// simpleYAMLPathKey 可直接用点号拼接、无需引号转义的 key。
var simpleYAMLPathKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// DiffYAMLContent 比较 base 与合并后的完整 YAML，返回所有修改项。
//
// 调用方传入的应是：
//   - base：合并前的基础内容
//   - compiled：overlay 合并进 base 之后的完整内容
//
// 处理流程：
//  1. 各解析一次 YAML 语法树，并 Decode 成 Go 值（避免重复解析）；
//  2. 递归比较，产出 path + op；
//  3. 用已解析的 compiled 语法树给 added / changed 填上 startLine / endLine。
//
// 空文档、只有 ---、null、~ 都按空 mapping 处理。返回的 slice 永不为 nil。
func DiffYAMLContent(base, compiled string) ([]OverlayChange, error) {
	_, baseValue, err := parseYAMLRoot(base)
	if err != nil {
		return nil, errors.Wrap(err, "parse base YAML")
	}
	compiledRoot, compiledValue, err := parseYAMLRoot(compiled)
	if err != nil {
		return nil, errors.Wrap(err, "parse compiled YAML")
	}

	var changes []OverlayChange
	diffYAMLValues(baseValue, compiledValue, "", &changes)
	if changes == nil {
		changes = []OverlayChange{}
	}

	attachCompiledLineRanges(compiledRoot, changes)
	return changes, nil
}

// parseYAMLRoot 解析 YAML，返回文档根节点及其 Decode 后的 Go 值。
// 空内容统一成空 mapping，避免后续把「空文件」和「根节点不是 map」混在一起处理。
func parseYAMLRoot(content string) (*yaml.Node, any, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" || trimmed == "---" || trimmed == "null" || trimmed == "~" {
		return &yaml.Node{Kind: yaml.MappingNode}, map[string]any{}, nil
	}

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, nil, err
	}
	root := &doc
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root = doc.Content[0]
	}

	var value any
	if err := root.Decode(&value); err != nil {
		return nil, nil, errors.Wrap(err, "decode YAML node")
	}
	if value == nil {
		value = map[string]any{}
	}
	return root, value, nil
}

// diffYAMLValues 比较同一路径上的两个值，并把差异追加到 out。
// path 是当前节点的 YAML 路径；根节点传空字符串。
//
// added / removed 只由 map 成员是否存在、数组下标是否越界决定；
// 两边路径都存在但值不同（含 null、空 map、类型切换）一律记为 changed。
func diffYAMLValues(base, compiled any, path string, out *[]OverlayChange) {
	baseMap, baseIsMap := asStringMap(base)
	compiledMap, compiledIsMap := asStringMap(compiled)
	if baseIsMap && compiledIsMap {
		diffYAMLMaps(baseMap, compiledMap, path, out)
		return
	}

	baseSlice, baseIsSlice := asSlice(base)
	compiledSlice, compiledIsSlice := asSlice(compiled)
	if baseIsSlice && compiledIsSlice {
		diffYAMLSlices(baseSlice, compiledSlice, path, out)
		return
	}

	if yamlValuesEqual(base, compiled) {
		return
	}
	*out = append(*out, OverlayChange{Path: pathOrRoot(path), Op: OverlayChangeOpChanged})
}

// diffYAMLMaps 比较两个 mapping。
// 只在「一边有、一边没有」的 key 上产出 added / removed；
// 两边都有的 key 继续往下递归，尽量落到更细的叶子路径。
func diffYAMLMaps(base, compiled map[string]any, path string, out *[]OverlayChange) {
	keys := make(map[string]struct{}, len(base)+len(compiled))
	for key := range base {
		keys[key] = struct{}{}
	}
	for key := range compiled {
		keys[key] = struct{}{}
	}
	sortedKeys := make([]string, 0, len(keys))
	for key := range keys {
		sortedKeys = append(sortedKeys, key)
	}
	sort.Strings(sortedKeys)

	for _, key := range sortedKeys {
		childPath := joinYAMLPath(path, key)
		baseValue, inBase := base[key]
		compiledValue, inCompiled := compiled[key]
		switch {
		case inBase && !inCompiled:
			*out = append(*out, OverlayChange{Path: childPath, Op: OverlayChangeOpRemoved})
		case !inBase && inCompiled:
			*out = append(*out, OverlayChange{Path: childPath, Op: OverlayChangeOpAdded})
		default:
			diffYAMLValues(baseValue, compiledValue, childPath, out)
		}
	}
}

// diffYAMLSlices 按数组下标比较。
func diffYAMLSlices(base, compiled []any, path string, out *[]OverlayChange) {
	for i := 0; i < max(len(base), len(compiled)); i++ {
		childPath := joinYAMLIndex(path, i)
		switch {
		case i >= len(base):
			*out = append(*out, OverlayChange{Path: childPath, Op: OverlayChangeOpAdded})
		case i >= len(compiled):
			*out = append(*out, OverlayChange{Path: childPath, Op: OverlayChangeOpRemoved})
		default:
			diffYAMLValues(base[i], compiled[i], childPath, out)
		}
	}
}

// asStringMap 尝试把值转成 map[string]any。
// yaml.v3 解到 any 时 mapping 即为 map[string]any。
func asStringMap(value any) (map[string]any, bool) {
	typed, ok := value.(map[string]any)
	return typed, ok
}

// asSlice 尝试把值转成 []any。yaml.v3 解到 any 时序列即为 []any。
func asSlice(value any) ([]any, bool) {
	typed, ok := value.([]any)
	return typed, ok
}

// yamlValuesEqual 比较两个叶子值是否相等。
// 先走 DeepEqual；仅当两边都是数值类型时，再用 float64 归一比较 int/float 差异。
// 字符串、bool 等不做数字转换，避免 "1.20"/"1.2"、"1"/1 被误判相等。
func yamlValuesEqual(left, right any) bool {
	if reflect.DeepEqual(left, right) {
		return true
	}
	if !isYAMLNumber(left) || !isYAMLNumber(right) {
		return false
	}
	return cast.ToFloat64(left) == cast.ToFloat64(right)
}

// isYAMLNumber 判断值是否为 Go 数值类型（不含可解析为数字的字符串）。
func isYAMLNumber(value any) bool {
	if value == nil {
		return false
	}
	switch reflect.ValueOf(value).Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

// joinYAMLPath 拼对象字段路径；特殊 key 使用可逆引号编码。
func joinYAMLPath(parent, key string) string {
	segment := encodeYAMLPathKey(key)
	if parent == "" {
		return segment
	}
	if strings.HasPrefix(segment, "[") {
		return parent + segment
	}
	return parent + "." + segment
}

// joinYAMLIndex 拼数组下标路径。
func joinYAMLIndex(parent string, index int) string {
	suffix := "[" + strconv.Itoa(index) + "]"
	if parent == "" {
		return suffix
	}
	return parent + suffix
}

// encodeYAMLPathKey 将 map key 编码为路径段。
func encodeYAMLPathKey(key string) string {
	if simpleYAMLPathKey.MatchString(key) {
		return key
	}
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(key)
	return `["` + escaped + `"]`
}

// pathOrRoot 根节点没有路径时用 "$" 占位；字面量 key "$" 会编码为 ["$"]，不会冲突。
func pathOrRoot(path string) string {
	if path == "" {
		return "$"
	}
	return path
}

// attachCompiledLineRanges 给已算出的 changes 补上合并结果中的行号。
func attachCompiledLineRanges(root *yaml.Node, changes []OverlayChange) {
	for i := range changes {
		if changes[i].Op == OverlayChangeOpRemoved {
			continue
		}
		node, ok := findYAMLNode(root, changes[i].Path)
		if !ok || node == nil {
			continue
		}
		start, end := yamlNodeLineRange(node)
		changes[i].StartLine = start
		changes[i].EndLine = end
	}
}

// findYAMLNode 按 path 在 YAML 语法树中定位节点。
func findYAMLNode(root *yaml.Node, path string) (*yaml.Node, bool) {
	if path == "" || path == "$" {
		return root, root != nil
	}
	segments, err := parseYAMLPath(path)
	if err != nil {
		return nil, false
	}
	current := root
	for _, segment := range segments {
		if current == nil {
			return nil, false
		}
		if segment.index != nil {
			if current.Kind != yaml.SequenceNode {
				return nil, false
			}
			idx := *segment.index
			if idx < 0 || idx >= len(current.Content) {
				return nil, false
			}
			current = current.Content[idx]
			continue
		}
		if current.Kind != yaml.MappingNode {
			return nil, false
		}
		found := false
		for i := 0; i+1 < len(current.Content); i += 2 {
			if current.Content[i].Value == segment.key {
				current = current.Content[i+1]
				found = true
				break
			}
		}
		if !found {
			return nil, false
		}
	}
	return current, true
}

// yamlPathSegment 是路径中的一段：要么是对象字段名，要么是数组下标。
type yamlPathSegment struct {
	key   string
	index *int
}

// parseYAMLPath 把路径字符串拆成段，与 joinYAMLPath / encodeYAMLPathKey 互逆。
// 例：
//
//	"image.tag" → [{key:image}, {key:tag}]
//	"env[0].name" → [{key:env}, {index:0}, {key:name}]
//	`annotations["nginx.ingress.kubernetes.io/rewrite-target"]` → 单个特殊 key
func parseYAMLPath(path string) ([]yamlPathSegment, error) {
	if path == "" || path == "$" {
		return nil, nil
	}

	var segments []yamlPathSegment
	remaining := path
	for remaining != "" {
		switch {
		case strings.HasPrefix(remaining, `["`):
			key, next, err := parseQuotedYAMLPathKey(remaining)
			if err != nil {
				return nil, errors.Wrapf(err, "invalid YAML path %q", path)
			}
			segments = append(segments, yamlPathSegment{key: key})
			remaining = next
			if remaining == "." {
				return nil, errors.Errorf("invalid YAML path %q", path)
			}
			remaining = strings.TrimPrefix(remaining, ".")
		case strings.HasPrefix(remaining, "["):
			end := strings.IndexByte(remaining, ']')
			if end <= 1 {
				return nil, errors.Errorf("invalid YAML path %q", path)
			}
			idx, err := strconv.Atoi(remaining[1:end])
			if err != nil {
				return nil, errors.Wrapf(err, "invalid YAML path index in %q", path)
			}
			segments = append(segments, yamlPathSegment{index: &idx})
			remaining = remaining[end+1:]
			if remaining == "." {
				return nil, errors.Errorf("invalid YAML path %q", path)
			}
			remaining = strings.TrimPrefix(remaining, ".")
		default:
			dot := strings.IndexByte(remaining, '.')
			bracket := strings.IndexByte(remaining, '[')
			end := len(remaining)
			if dot >= 0 {
				end = dot
			}
			if bracket >= 0 && bracket < end {
				end = bracket
			}
			key := remaining[:end]
			if key == "" || !simpleYAMLPathKey.MatchString(key) {
				return nil, errors.Errorf("invalid YAML path %q", path)
			}
			segments = append(segments, yamlPathSegment{key: key})
			remaining = remaining[end:]
			if remaining == "." {
				return nil, errors.Errorf("invalid YAML path %q", path)
			}
			remaining = strings.TrimPrefix(remaining, ".")
		}
	}
	return segments, nil
}

// parseQuotedYAMLPathKey 解析 ["..."] 形式的 key，返回解码后的 key 与剩余路径。
func parseQuotedYAMLPathKey(path string) (string, string, error) {
	if !strings.HasPrefix(path, `["`) {
		return "", "", errors.New("quoted key must start with [\"")
	}
	var b strings.Builder
	i := 2
	for i < len(path) {
		r, size := utf8.DecodeRuneInString(path[i:])
		switch r {
		case '\\':
			if i+size >= len(path) {
				return "", "", errors.New("truncated escape in quoted key")
			}
			next, nextSize := utf8.DecodeRuneInString(path[i+size:])
			if next != '\\' && next != '"' {
				return "", "", errors.New("invalid escape in quoted key")
			}
			b.WriteRune(next)
			i += size + nextSize
		case '"':
			rest := path[i+size:]
			if !strings.HasPrefix(rest, "]") {
				return "", "", errors.New("quoted key must end with \"]")
			}
			return b.String(), rest[1:], nil
		default:
			b.WriteRune(r)
			i += size
		}
	}
	return "", "", errors.New("unclosed quoted key")
}

// yamlNodeLineRange 返回节点在原文中的起止行号（1-based，闭区间）。
func yamlNodeLineRange(node *yaml.Node) (int, int) {
	start := node.Line
	end := maxYAMLNodeLine(node)
	if start <= 0 {
		return 0, 0
	}
	if end < start {
		end = start
	}
	return start, end
}

// maxYAMLNodeLine 递归取节点子树中的最大行号。
func maxYAMLNodeLine(node *yaml.Node) int {
	if node == nil {
		return 0
	}
	maxLine := node.Line
	for _, child := range node.Content {
		if line := maxYAMLNodeLine(child); line > maxLine {
			maxLine = line
		}
	}
	return maxLine
}
