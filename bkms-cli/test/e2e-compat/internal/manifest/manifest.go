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

// Package manifest 解析历史版本矩阵测试的版本号与命令清单。
package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// removePrefix 清单中以该前缀开头的行表示从本版本起移除该命令。
const removePrefix = "-"

// Version 语义化版本号，仅比较 major.minor.patch。
type Version struct {
	Raw                 string
	Major, Minor, Patch int
}

// ParseVersion 解析 "1.0.7" 或 "v1.0.7" 形式的版本号。
func ParseVersion(raw string) (Version, error) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "v")
	v := Version{Raw: raw}
	n, err := fmt.Sscanf(raw, "%d.%d.%d", &v.Major, &v.Minor, &v.Patch)
	if err != nil || n != 3 {
		return v, fmt.Errorf("invalid version %q", raw)
	}
	return v, nil
}

// AtLeast 判断版本是否 >= major.minor.patch。
func (v Version) AtLeast(major, minor, patch int) bool {
	if v.Major != major {
		return v.Major > major
	}
	if v.Minor != minor {
		return v.Minor > minor
	}
	return v.Patch >= patch
}

// Load 按版本升序累积 dir 下的 v<版本>.txt，得到截至 ver 的完整命令清单。
// 普通行新增命令，"-<命令>" 行移除此前版本已有的命令。
func Load(dir string, ver Version) ([]string, error) {
	versions, err := listVersions(dir, ver)
	if err != nil {
		return nil, err
	}

	var full []string
	for _, v := range versions {
		name := fmt.Sprintf("v%s.txt", v.Raw)
		lines, readErr := readFile(filepath.Join(dir, name))
		if readErr != nil {
			return nil, readErr
		}
		for _, line := range lines {
			if cmd, ok := strings.CutPrefix(line, removePrefix); ok {
				cmd = strings.TrimSpace(cmd)
				if !slices.Contains(full, cmd) {
					return nil, fmt.Errorf("%s removes %q, which is not in earlier manifests", name, cmd)
				}
				full = slices.DeleteFunc(full, func(c string) bool { return c == cmd })
				continue
			}
			if !slices.Contains(full, line) {
				full = append(full, line)
			}
		}
	}
	return full, nil
}

// listVersions 返回 dir 中不高于 ver 的清单版本（升序），且必须包含 ver 本身。
func listVersions(dir string, ver Version) ([]Version, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read manifests dir: %w", err)
	}
	var versions []Version
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, "v") || !strings.HasSuffix(name, ".txt") {
			continue
		}
		v, parseErr := ParseVersion(strings.TrimSuffix(name, ".txt"))
		if parseErr != nil {
			return nil, fmt.Errorf("invalid manifest file name %s: %w", name, parseErr)
		}
		if ver.AtLeast(v.Major, v.Minor, v.Patch) {
			versions = append(versions, v)
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		return !versions[i].AtLeast(versions[j].Major, versions[j].Minor, versions[j].Patch)
	})
	if len(versions) == 0 || versions[len(versions)-1].Raw != ver.Raw {
		return nil, fmt.Errorf("manifest v%s.txt not found", ver.Raw)
	}
	return versions, nil
}

// readFile 读取清单文件，忽略空行与 # 注释。
func readFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", filepath.Base(path), err)
	}
	var lines []string
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	return lines, nil
}
