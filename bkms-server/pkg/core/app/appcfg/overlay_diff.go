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
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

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
// Path 使用点号与下标，例如 image.tag、env[0].name。
// StartLine / EndLine 是合并结果中的 1-based 行号（闭区间），只对 added / changed 有意义；
// removed 在合并结果里已经不存在，行号保持 0。
type OverlayChange struct {
	Path      string
	Op        OverlayChangeOp
	StartLine int
	EndLine   int
}

// DiffYAMLContent 比较 base 与合并后的完整 YAML，返回所有修改项。
//
// 调用方传入的应是：
//   - base：合并前的基础内容
//   - compiled：overlay 合并进 base 之后的完整内容
//
// 处理流程：
//  1. 两边 YAML 反序列化为 Go 值；
//  2. 递归比较，产出 path + op；
//  3. 再解析合并结果的语法树，给 added / changed 填上 startLine / endLine。
//
// 空文档、只有 ---、null、~ 都按空 mapping 处理。返回的 slice 永不为 nil。
func DiffYAMLContent(base, compiled string) ([]OverlayChange, error) {
	// 1) 先解析成任意 Go 值，后面按 map / slice / 标量分支比较。
	baseValue, err := unmarshalYAMLValue(base)
	if err != nil {
		return nil, errors.Wrap(err, "parse base YAML")
	}
	compiledValue, err := unmarshalYAMLValue(compiled)
	if err != nil {
		return nil, errors.Wrap(err, "parse compiled YAML")
	}

	// 2) 递归 diff，只记录真正发生变化的路径。
	var changes []OverlayChange
	diffYAMLValues(baseValue, compiledValue, "", &changes)
	if changes == nil {
		// 保证 JSON 序列化为 []，而不是 null。
		changes = []OverlayChange{}
	}

	// 3) 用合并结果里的行号，方便前端直接做编辑器装饰。
	if err := attachCompiledLineRanges(compiled, changes); err != nil {
		return nil, err
	}
	return changes, nil
}

// unmarshalYAMLValue 把 YAML 文本解成 any。
// 空内容统一成空 map，避免后续把「空文件」和「根节点不是 map」混在一起处理。
func unmarshalYAMLValue(content string) (any, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" || trimmed == "---" || trimmed == "null" || trimmed == "~" {
		return map[string]any{}, nil
	}
	var value any
	if err := yaml.Unmarshal([]byte(content), &value); err != nil {
		return nil, err
	}
	if value == nil {
		return map[string]any{}, nil
	}
	return value, nil
}

// diffYAMLValues 比较同一路径上的两个值，并把差异追加到 out。
// path 是当前节点的 YAML 路径；根节点传空字符串。
func diffYAMLValues(base, compiled any, path string, out *[]OverlayChange) {
	// 两边都是对象：按 key 逐个比较。
	baseMap, baseIsMap := asStringMap(base)
	compiledMap, compiledIsMap := asStringMap(compiled)
	if baseIsMap && compiledIsMap {
		diffYAMLMaps(baseMap, compiledMap, path, out)
		return
	}

	// 两边都是数组：按下标逐个比较。
	baseSlice, baseIsSlice := asSlice(base)
	compiledSlice, compiledIsSlice := asSlice(compiled)
	if baseIsSlice && compiledIsSlice {
		diffYAMLSlices(baseSlice, compiledSlice, path, out)
		return
	}

	// 标量，或类型不一致（例如一边是字符串、一边是对象）：整段记成一条变更。
	if yamlValuesEqual(base, compiled) {
		return
	}
	op := OverlayChangeOpChanged
	switch {
	case base == nil || isEmptyMap(base):
		// base 为空、合并结果有值 → 视为新增。
		if compiled != nil && !isEmptyMap(compiled) {
			op = OverlayChangeOpAdded
		}
	case compiled == nil || isEmptyMap(compiled):
		// 合并结果为空、base 有值 → 视为删除。
		op = OverlayChangeOpRemoved
	}
	*out = append(*out, OverlayChange{Path: pathOrRoot(path), Op: op})
}

// diffYAMLMaps 比较两个 mapping。
// 只在「一边有、一边没有」的 key 上产出 added / removed；
// 两边都有的 key 继续往下递归，尽量落到更细的叶子路径。
func diffYAMLMaps(base, compiled map[string]any, path string, out *[]OverlayChange) {
	// 取并集，保证漏掉的 key 也会被扫到。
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
	// 排序后结果稳定，方便测试断言与前端展示。
	sort.Strings(sortedKeys)

	for _, key := range sortedKeys {
		childPath := joinYAMLPath(path, key)
		baseValue, inBase := base[key]
		compiledValue, inCompiled := compiled[key]
		switch {
		case inBase && !inCompiled:
			// 整棵子树在合并结果里消失，只记一条 removed，不再展开叶子。
			*out = append(*out, OverlayChange{Path: childPath, Op: OverlayChangeOpRemoved})
		case !inBase && inCompiled:
			// 整棵子树是新增的，只记一条 added。
			*out = append(*out, OverlayChange{Path: childPath, Op: OverlayChangeOpAdded})
		default:
			diffYAMLValues(baseValue, compiledValue, childPath, out)
		}
	}
}

// diffYAMLSlices 按数组下标比较。
// 多出来的元素记 added，少掉的元素记 removed，公共下标继续递归。
func diffYAMLSlices(base, compiled []any, path string, out *[]OverlayChange) {
	maxLen := len(base)
	if len(compiled) > maxLen {
		maxLen = len(compiled)
	}
	for i := 0; i < maxLen; i++ {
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
// yaml.v3 在少数场景会解出 map[any]any，这里统一转成 string key。
func asStringMap(value any) (map[string]any, bool) {
	if value == nil {
		return nil, false
	}
	switch typed := value.(type) {
	case map[string]any:
		return typed, true
	case map[any]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			keyStr, ok := key.(string)
			if !ok {
				keyStr = fmt.Sprint(key)
			}
			out[keyStr] = item
		}
		return out, true
	default:
		return nil, false
	}
}

// asSlice 尝试把值转成 []any。除了 []any，也兼容其它切片类型。
func asSlice(value any) ([]any, bool) {
	if value == nil {
		return nil, false
	}
	switch typed := value.(type) {
	case []any:
		return typed, true
	default:
		rv := reflect.ValueOf(value)
		if rv.Kind() != reflect.Slice {
			return nil, false
		}
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out, true
	}
}

// isEmptyMap 判断值是否为空 mapping。
func isEmptyMap(value any) bool {
	m, ok := asStringMap(value)
	return ok && len(m) == 0
}

// yamlValuesEqual 比较两个叶子值是否相等。
// 先走 DeepEqual；再借助 cast.ToFloat64E 把不同数值类型归一后比较，
// 避免 YAML 解出 int 与 float64 时被误判成 changed。
func yamlValuesEqual(left, right any) bool {
	if reflect.DeepEqual(left, right) {
		return true
	}
	leftFloat, leftErr := cast.ToFloat64E(left)
	rightFloat, rightErr := cast.ToFloat64E(right)
	if leftErr != nil || rightErr != nil {
		return false
	}
	return leftFloat == rightFloat
}

// joinYAMLPath 拼对象字段路径："" + "image" → "image"；"image" + "tag" → "image.tag"。
func joinYAMLPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

// joinYAMLIndex 拼数组下标路径："" + 0 → "[0]"；"env" + 1 → "env[1]"。
func joinYAMLIndex(parent string, index int) string {
	suffix := "[" + strconv.Itoa(index) + "]"
	if parent == "" {
		return suffix
	}
	return parent + suffix
}

// pathOrRoot 根节点没有路径时用 "$" 占位，避免返回空字符串。
func pathOrRoot(path string) string {
	if path == "" {
		return "$"
	}
	return path
}

// attachCompiledLineRanges 给已算出的 changes 补上合并结果中的行号。
// removed 项在 compiled 里不存在，跳过；找不到节点时也跳过，保留 path / op。
func attachCompiledLineRanges(compiled string, changes []OverlayChange) error {
	if len(changes) == 0 {
		return nil
	}
	root, err := parseYAMLNode(compiled)
	if err != nil {
		return errors.Wrap(err, "parse compiled YAML for line ranges")
	}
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
	return nil
}

// parseYAMLNode 解析 YAML 语法树，返回文档根节点。
// 后面按 path 在树上定位节点时，需要节点自带的 Line 信息。
func parseYAMLNode(content string) (*yaml.Node, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" || trimmed == "---" || trimmed == "null" || trimmed == "~" {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, err
	}
	// DocumentNode 的 Content[0] 才是真正的根 mapping / sequence。
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return doc.Content[0], nil
	}
	return &doc, nil
}

// findYAMLNode 按 path 在 YAML 语法树中定位节点。
// path 为空或 "$" 时返回根节点。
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
		// 数组下标：当前节点必须是 sequence。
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
		// 对象字段：MappingNode 的 Content 是 [key, value, key, value, ...]。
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

// parseYAMLPath 把路径字符串拆成段。
// 例：
//
//	"image.tag"     → [{key:image}, {key:tag}]
//	"env[0].name"   → [{key:env}, {index:0}, {key:name}]
//	"items[1]"      → [{key:items}, {index:1}]
func parseYAMLPath(path string) ([]yamlPathSegment, error) {
	var segments []yamlPathSegment
	remaining := path
	for remaining != "" {
		switch {
		case strings.HasPrefix(remaining, "["):
			// 形如 [0] 或接在字段后的 [1]；这里处理 residual 以 [ 开头的情况。
			end := strings.IndexByte(remaining, ']')
			if end <= 1 {
				return nil, errors.Errorf("invalid YAML path %q", path)
			}
			idx, err := strconv.Atoi(remaining[1:end])
			if err != nil {
				return nil, errors.Wrapf(err, "invalid YAML path index in %q", path)
			}
			segments = append(segments, yamlPathSegment{index: &idx})
			// 吃掉 "]."，继续解析后续字段。
			remaining = strings.TrimPrefix(remaining[end+1:], ".")
		default:
			// 取到下一个 '.' 或 '[' 之前的字段名。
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
			if key == "" {
				return nil, errors.Errorf("invalid YAML path %q", path)
			}
			segments = append(segments, yamlPathSegment{key: key})
			remaining = strings.TrimPrefix(remaining[end:], ".")
		}
	}
	return segments, nil
}

// yamlNodeLineRange 返回节点在原文中的起止行号（1-based，闭区间）。
// 结束行取该节点及其所有子节点中的最大 Line。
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
