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
	"context"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// OverlayMergePreview 是 overlay 与 base 合并预览的结果。
type OverlayMergePreview struct {
	CompiledContent string
	Changes         []OverlayChange
}

// PreviewOverlayMerge 读取 base 一次，合并 overlay，并在 YAML 场景下生成高亮修改项。
// base 与 compiled 来自同一份快照，避免合并与 diff 读到不同版本的 base。
// 非 YAML 格式（如 TAF）仍返回合并结果，Changes 为空数组。
func PreviewOverlayMerge(
	ctx context.Context,
	db *mongo.Database,
	baseFile *AppConfigFile,
	overlayContent string,
) (*OverlayMergePreview, error) {
	baseEditor, err := NewAppConfigFileEditor(db, baseFile)
	if err != nil {
		return nil, errors.Wrap(err, "create base file editor")
	}
	baseContent, err := baseEditor.GetCompiledContent(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "get base content")
	}

	compiledContent, err := mergeAppContent(ctx, db, baseFile, baseContent, &overlayContent)
	if err != nil {
		return nil, errors.Wrap(err, "merge overlay content")
	}

	changes := []OverlayChange{}
	if baseFile.GetConfigFormat() == FileFormatYAML {
		changes, err = DiffYAMLContent(baseContent, compiledContent)
		if err != nil {
			return nil, errors.Wrap(err, "diff overlay merge result")
		}
	}

	return &OverlayMergePreview{
		CompiledContent: compiledContent,
		Changes:         changes,
	}, nil
}
