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

package yaml

import (
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pkg/errors"
	"gopkg.in/yaml.v3"
)

// ChangeOp describes the kind of change on a YAML path.
type ChangeOp string

const (
	// ChangeOpAdded means the path exists only in target.
	ChangeOpAdded ChangeOp = "added"
	// ChangeOpChanged means the path exists in both base and target with different values.
	ChangeOpChanged ChangeOp = "changed"
	// ChangeOpRemoved means the path exists only in base.
	ChangeOpRemoved ChangeOp = "removed"
)

// Change represents a semantic YAML diff item with 1-based line range in target.
// StartLine / EndLine are 0 for removed items.
type Change struct {
	Path      string
	Op        ChangeOp
	StartLine int
	EndLine   int
}

var simplePathKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type mapEntry struct {
	keyNode *yaml.Node
	valNode *yaml.Node
}

// Diff compares base and target YAML semantically and returns structured changes
// with 1-based line ranges in target. Empty / comment-only / null documents are
// treated as empty mappings. The returned slice is never nil.
func Diff(base, target string) ([]Change, error) {
	_, baseVal, err := parseRoot(base)
	if err != nil {
		return nil, errors.Wrap(err, "parse base YAML")
	}
	targetRoot, targetVal, err := parseRoot(target)
	if err != nil {
		return nil, errors.Wrap(err, "parse target YAML")
	}

	targetLines := strings.Split(strings.ReplaceAll(target, "\r\n", "\n"), "\n")
	changes := []Change{}
	diffValues(baseVal, targetVal, nil, targetRoot, "", targetLines, &changes)
	return changes, nil
}

func parseRoot(content string) (*yaml.Node, any, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" || trimmed == "---" || trimmed == "null" || trimmed == "~" {
		return &yaml.Node{Kind: yaml.MappingNode}, map[string]any{}, nil
	}

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, nil, err
	}
	if doc.Kind == 0 {
		return &yaml.Node{Kind: yaml.MappingNode}, map[string]any{}, nil
	}
	root := &doc
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root = doc.Content[0]
	}

	var val any
	if err := root.Decode(&val); err != nil {
		return nil, nil, errors.Wrap(err, "decode YAML node")
	}
	if val == nil {
		val = map[string]any{}
	}
	return root, val, nil
}

func diffValues(
	base, target any,
	keyNode, valNode *yaml.Node,
	path string,
	lines []string,
	out *[]Change,
) {
	if baseMap, ok1 := base.(map[string]any); ok1 {
		if targetMap, ok2 := target.(map[string]any); ok2 {
			diffMaps(baseMap, targetMap, valNode, path, lines, out)
			return
		}
	}

	if baseSlice, ok1 := base.([]any); ok1 {
		if targetSlice, ok2 := target.([]any); ok2 {
			diffSlices(baseSlice, targetSlice, valNode, path, lines, out)
			return
		}
	}

	if valuesEqual(base, target) {
		return
	}
	start, end := entryLineRange(keyNode, valNode, lines)
	*out = append(*out, Change{
		Path:      pathOrRoot(path),
		Op:        ChangeOpChanged,
		StartLine: start,
		EndLine:   end,
	})
}

func diffMaps(
	base, target map[string]any,
	targetNode *yaml.Node,
	path string,
	lines []string,
	out *[]Change,
) {
	entries := mapEntries(targetNode)
	keys := make(map[string]struct{}, len(base)+len(target))
	for k := range base {
		keys[k] = struct{}{}
	}
	for k := range target {
		keys[k] = struct{}{}
	}
	sortedKeys := make([]string, 0, len(keys))
	for k := range keys {
		sortedKeys = append(sortedKeys, k)
	}
	sort.Strings(sortedKeys)

	for _, k := range sortedKeys {
		childPath := joinPath(path, k)
		baseVal, inBase := base[k]
		targetVal, inTarget := target[k]
		entry := entries[k]
		switch {
		case inBase && !inTarget:
			*out = append(*out, Change{Path: childPath, Op: ChangeOpRemoved})
		case !inBase && inTarget:
			start, end := entryLineRange(entry.keyNode, entry.valNode, lines)
			*out = append(*out, Change{
				Path:      childPath,
				Op:        ChangeOpAdded,
				StartLine: start,
				EndLine:   end,
			})
		default:
			diffValues(baseVal, targetVal, entry.keyNode, entry.valNode, childPath, lines, out)
		}
	}
}

func diffSlices(
	base, target []any,
	targetNode *yaml.Node,
	path string,
	lines []string,
	out *[]Change,
) {
	for i := 0; i < max(len(base), len(target)); i++ {
		childPath := joinIndex(path, i)
		var elemNode *yaml.Node
		if targetNode != nil && targetNode.Kind == yaml.SequenceNode && i < len(targetNode.Content) {
			elemNode = targetNode.Content[i]
		}
		switch {
		case i >= len(base):
			start, end := entryLineRange(nil, elemNode, lines)
			*out = append(*out, Change{
				Path:      childPath,
				Op:        ChangeOpAdded,
				StartLine: start,
				EndLine:   end,
			})
		case i >= len(target):
			*out = append(*out, Change{Path: childPath, Op: ChangeOpRemoved})
		default:
			diffValues(base[i], target[i], nil, elemNode, childPath, lines, out)
		}
	}
}

// valuesEqual compares two YAML leaf values.
// yaml.v3 decodes numbers into int, int64, uint64, or float64; integers are compared
// exactly to avoid float64 precision loss above 2^53.
func valuesEqual(left, right any) bool {
	if reflect.DeepEqual(left, right) {
		return true
	}
	ls, lSigned := asInt64(left)
	rs, rSigned := asInt64(right)
	lu, lUnsigned := left.(uint64)
	ru, rUnsigned := right.(uint64)
	switch {
	case lSigned && rSigned:
		return ls == rs
	case lUnsigned && rUnsigned:
		return lu == ru
	case lSigned && rUnsigned:
		return ls >= 0 && ru <= math.MaxInt64 && ls == int64(ru)
	case lUnsigned && rSigned:
		return rs >= 0 && lu <= math.MaxInt64 && rs == int64(lu)
	}
	lf, lNum := asFloat64(left)
	rf, rNum := asFloat64(right)
	return lNum && rNum && lf == rf
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	default:
		return 0, false
	}
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	default:
		return 0, false
	}
}

func joinPath(parent, key string) string {
	seg := encodePathKey(key)
	if parent == "" {
		return seg
	}
	if strings.HasPrefix(seg, "[") {
		return parent + seg
	}
	return parent + "." + seg
}

func joinIndex(parent string, index int) string {
	return parent + "[" + strconv.Itoa(index) + "]"
}

func encodePathKey(key string) string {
	if simplePathKey.MatchString(key) {
		return key
	}
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(key)
	return `["` + escaped + `"]`
}

func pathOrRoot(path string) string {
	if path == "" {
		return "$"
	}
	return path
}

func mapEntries(node *yaml.Node) map[string]mapEntry {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	entries := make(map[string]mapEntry, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		entries[k.Value] = mapEntry{keyNode: k, valNode: v}
	}
	return entries
}

// entryLineRange returns the 1-based inclusive line range for an entry,
// starting at keyNode.Line when present so block maps/lists include their key line.
func entryLineRange(keyNode, valNode *yaml.Node, lines []string) (int, int) {
	start := 0
	if keyNode != nil && keyNode.Line > 0 {
		start = keyNode.Line
	} else if valNode != nil && valNode.Line > 0 {
		start = valNode.Line
	}
	if start <= 0 {
		return 0, 0
	}

	end := max(start, nodeEndLine(keyNode, lines), nodeEndLine(valNode, lines))
	return start, end
}

func nodeEndLine(node *yaml.Node, lines []string) int {
	if node == nil || node.Line <= 0 {
		return 0
	}
	if node.Kind == yaml.AliasNode {
		return node.Line
	}
	if node.Kind == yaml.ScalarNode {
		return scalarEndLine(node, lines)
	}

	maxLine := node.Line
	for _, child := range node.Content {
		if line := nodeEndLine(child, lines); line > maxLine {
			maxLine = line
		}
	}
	return maxLine
}

// scalarEndLine computes the end line for scalar nodes, including | / > block scalars
// and multiline strings.
func scalarEndLine(node *yaml.Node, lines []string) int {
	start := node.Line
	if node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 && start <= len(lines) {
		parentIndent := blockScalarParentIndent(lines[start-1])
		end := start
		for idx := start; idx < len(lines); idx++ {
			if strings.TrimSpace(lines[idx]) == "" {
				continue
			}
			if leadingSpaces(lines[idx]) <= parentIndent {
				break
			}
			end = idx + 1
		}
		return end
	}

	if n := strings.Count(node.Value, "\n"); n > 0 {
		if end := start + n; end <= len(lines) {
			return end
		}
		return len(lines)
	}
	return start
}

// blockScalarParentIndent returns the indentation boundary for a block scalar header line.
// For sequence items with mapping keys (e.g. "  - config: |"), the boundary is the key's
// column; for direct sequence block scalars (e.g. "  - |"), it is the "-" indicator's column.
func blockScalarParentIndent(line string) int {
	pos := leadingSpaces(line)
	for pos < len(line) && line[pos] == '-' && (pos+1 == len(line) || line[pos+1] == ' ') {
		dashIndent := pos
		pos++
		for pos < len(line) && line[pos] == ' ' {
			pos++
		}
		if pos < len(line) && (line[pos] == '|' || line[pos] == '>') {
			return dashIndent
		}
	}
	return pos
}

func leadingSpaces(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}
