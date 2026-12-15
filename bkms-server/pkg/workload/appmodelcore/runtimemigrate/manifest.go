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

package runtimemigrate

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
)

// BuildBackupManifest 将内存中的 MigrationPlan 组装为可持久化的脱敏备份清单。
func BuildBackupManifest(plan *MigrationPlan, now time.Time) *BackupManifest {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	entries := make([]BackupEntry, len(plan.Plans))
	copy(entries, plan.Plans)
	return &BackupManifest{
		SchemaVersion: SchemaVersion,
		CreatedAt:     now.UTC(),
		Filter:        plan.Filter,
		Options:       plan.Options,
		Summary:       plan.Summary,
		Entries:       entries,
	}
}

// ValidateManifest 校验备份清单的 schemaVersion 与必填字段，防止加载损坏或格式不兼容的文件。
func ValidateManifest(m *BackupManifest) error {
	if m == nil {
		return errors.New("backup manifest is nil")
	}
	if m.SchemaVersion != SchemaVersion {
		return errors.Errorf(
			"unsupported backup manifest schemaVersion %d (expected %d)",
			m.SchemaVersion,
			SchemaVersion,
		)
	}
	seen := make(map[string]struct{}, len(m.Entries))
	for i, entry := range m.Entries {
		if entry.AppID == "" {
			return errors.Errorf("backup manifest entry %d has empty appID", i)
		}
		if entry.TenantID == "" {
			return errors.Errorf("backup manifest entry %s has empty tenantID", entry.AppID)
		}
		if _, dup := seen[entry.AppID]; dup {
			return errors.Errorf("backup manifest contains duplicate appID %s", entry.AppID)
		}
		seen[entry.AppID] = struct{}{}
		if entry.Action == ActionBackfill && entry.Target == nil {
			return errors.Errorf("backup manifest entry %s has action backfill without target", entry.AppID)
		}
	}
	return nil
}

// WriteManifest 将备份清单以缩进 JSON 写入 w。
func WriteManifest(w io.Writer, m *BackupManifest) error {
	if err := ValidateManifest(m); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return errors.Wrap(err, "encode backup manifest")
	}
	return nil
}

// SaveManifestFile 将备份清单原子写入指定路径（权限 0o600，先写临时文件再 rename）。
func SaveManifestFile(path string, m *BackupManifest) error {
	if err := ValidateManifest(m); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return errors.Wrapf(err, "create manifest directory %s", dir)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return errors.Wrap(err, "marshal backup manifest")
	}
	data = append(data, '\n')

	tmpPath := path + ".tmp"
	if err = os.WriteFile(tmpPath, data, 0o600); err != nil {
		return errors.Wrapf(err, "write temp manifest file %s", tmpPath)
	}
	if err = os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return errors.Wrapf(err, "rename manifest file %s", path)
	}
	return nil
}

// ReadManifest 从 r 读取并校验备份清单。
func ReadManifest(r io.Reader) (*BackupManifest, error) {
	var m BackupManifest
	dec := json.NewDecoder(r)
	if err := dec.Decode(&m); err != nil {
		return nil, errors.Wrap(err, "decode backup manifest")
	}
	if err := ValidateManifest(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

// LoadManifestFile 从本地文件读取并校验备份清单。
func LoadManifestFile(path string) (*BackupManifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.Wrapf(err, "open backup manifest %s", path)
	}
	defer f.Close()
	m, err := ReadManifest(f)
	if err != nil {
		return nil, errors.Wrapf(err, "load backup manifest %s", path)
	}
	return m, nil
}

// FilterManifestEntries 按 ScopeFilter 筛选备份清单中的条目。
// 显式指定的 appID 若在清单中不存在，直接报错避免误以为成功处理。
func FilterManifestEntries(entries []BackupEntry, filter ScopeFilter) ([]BackupEntry, error) {
	if filter.IsEmpty() {
		out := make([]BackupEntry, len(entries))
		copy(out, entries)
		return out, nil
	}

	appIDList := normalizeIDs(filter.AppIDs)
	appIDSet := lo.SliceToMap(appIDList, func(id string) (string, struct{}) { return id, struct{}{} })

	out := make([]BackupEntry, 0, len(entries))
	matchedIDs := make(map[string]struct{}, len(appIDSet))
	for _, entry := range entries {
		if filter.WorkspaceID != "" && entry.WorkspaceID != filter.WorkspaceID {
			continue
		}
		if len(appIDSet) > 0 {
			if _, ok := appIDSet[entry.AppID]; !ok {
				continue
			}
			matchedIDs[entry.AppID] = struct{}{}
		}
		out = append(out, entry)
	}

	for _, id := range appIDList {
		if _, ok := matchedIDs[id]; !ok {
			return nil, errors.Errorf("app %s not found in backup manifest under current scope filter", id)
		}
	}
	return out, nil
}
