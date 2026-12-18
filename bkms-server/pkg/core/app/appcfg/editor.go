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
	"log/slog"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	yamlutil "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/yaml"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// EditableContentField shows which field of the app config file can be edited by the user,
// for example, "Content" means the user may edit the "Content" field using the editor
// provided by the UI.
type EditableContentField string

const (
	// EditableContentFieldNone means no field is editable for current app config file.
	EditableContentFieldNone EditableContentField = "none"
	// EditableContentFieldContent means the "Content" field is editable.
	EditableContentFieldContent EditableContentField = "content"
	// EditableContentFieldOverlayContent means the "OverlayContent" field is editable.
	EditableContentFieldOverlayContent EditableContentField = "overlayContent"
)

// AppConfigFileEditor is an interface for editing the app config file.
//
// IMPORTANT: The Set* methods only modify the in-memory object, it's the caller's responsibility
// to persist the changes to the storage.
type AppConfigFileEditor interface {
	// GetEditableContentField returns the editable field of the app config file content.
	GetEditableContentField() EditableContentField

	// SetContent try to set the content of the app config file.
	SetContent(content string) error
	// SetOverlayContent try to set the overlay content of the app config file.
	SetOverlayContent(content string) error

	// GetCompiledContent returns the compiled content of the app config file.
	GetCompiledContent(ctx context.Context) (string, error)
}

// NewAppConfigFileEditor creates an editor object based on the given file object.
func NewAppConfigFileEditor(
	db *mongo.Database,
	acf *AppConfigFile,
) (AppConfigFileEditor, error) {
	switch acf.ContentSourceType {
	case ContentSourceTypeLocal:
		return newLocalAppConfigFileEditor(db, acf), nil
	case ContentSourceTypeBSCP:
		return newBSCPAppConfigFileEditor(db, acf), nil
	default:
		return nil, errors.New("invalid content source type")
	}
}

// LocalAppConfigFileEditor for ContentSourceType: local
type LocalAppConfigFileEditor struct {
	db  *mongo.Database
	acf *AppConfigFile
}

// newLocalAppConfigFileEditor creates a new LocalAppConfigFileEditor
func newLocalAppConfigFileEditor(
	db *mongo.Database,
	acf *AppConfigFile,
) AppConfigFileEditor {
	return &LocalAppConfigFileEditor{db: db, acf: acf}
}

// GetEditableContentField returns the editable field of the app config file content
func (e *LocalAppConfigFileEditor) GetEditableContentField() EditableContentField {
	switch e.acf.Type {
	case AppConfigFileTypeNormal:
		return EditableContentFieldContent
	case AppConfigFileTypeOverlay:
		return EditableContentFieldOverlayContent
	default:
		return EditableContentFieldNone
	}
}

// SetContent ...
func (e *LocalAppConfigFileEditor) SetContent(content string) error {
	if e.acf.Type != AppConfigFileTypeNormal {
		return errors.New("only normal app config file can set")
	}
	e.acf.Content = &content
	return nil
}

// SetOverlayContent ...
func (e *LocalAppConfigFileEditor) SetOverlayContent(content string) error {
	if e.acf.Type != AppConfigFileTypeOverlay {
		return errors.New("only overlay app config file can set")
	}
	e.acf.OverlayContent = &content
	return nil
}

// GetCompiledContent ...
func (e *LocalAppConfigFileEditor) GetCompiledContent(ctx context.Context) (string, error) {
	switch e.acf.Type {
	// Normal 类型，直接取 Content 字段内容
	case AppConfigFileTypeNormal:
		if e.acf.Content == nil {
			return "", errors.New("app config file content is empty")
		}
		return *e.acf.Content, nil
	// Overlay 类型，需要先获取 BaseContent，再与 OverlayContent 合并
	case AppConfigFileTypeOverlay:
		provider, err := NewBaseContentProvider(e.db, e.acf)
		if err != nil {
			return "", errors.Wrap(err, "create base content provider")
		}

		info, err := provider.GetInfo(ctx)
		if err != nil {
			return "", errors.Wrap(err, "get base content info")
		}

		result, err := mergeAppContent(ctx, e.db, e.acf, info.Content, e.acf.OverlayContent)
		if err != nil {
			return "", errors.Wrap(err, "merge content")
		}
		return result, nil
	}

	return "", errors.Errorf("invalid app config file type: %s", e.acf.Type)
}

var _ AppConfigFileEditor = (*LocalAppConfigFileEditor)(nil)

// BSCPAppConfigFileEditor for ContentSourceType: BSCP
type BSCPAppConfigFileEditor struct {
	db  *mongo.Database
	acf *AppConfigFile
}

// newBSCPAppConfigFileEditor creates a new BSCPAppConfigFileEditor.
func newBSCPAppConfigFileEditor(
	db *mongo.Database,
	acf *AppConfigFile,
) AppConfigFileEditor {
	return &BSCPAppConfigFileEditor{db: db, acf: acf}
}

// GetEditableContentField returns the editable field of the app config file content
func (e *BSCPAppConfigFileEditor) GetEditableContentField() EditableContentField {
	switch e.acf.Type {
	case AppConfigFileTypeNormal:
		// For BSCP values, only editing the OverlayContent of normal file is supported.
		return EditableContentFieldOverlayContent
	default:
		return EditableContentFieldNone
	}
}

// SetContent set the content field for BSCP app config file, always return error
// because writing content is not allowed for bscp source type.
func (e *BSCPAppConfigFileEditor) SetContent(_ string) error {
	return errors.New("unable to set content for bscp source type")
}

// SetOverlayContent set the overlay content field for BSCP app config file, only allowed for normal
// app config file. The overlay content is used for patching the original content.
func (e *BSCPAppConfigFileEditor) SetOverlayContent(content string) error {
	if e.acf.Type == AppConfigFileTypeOverlay {
		return errors.New("only normal app config file can set overlay content for bscp source type")
	}
	e.acf.OverlayContent = &content
	return nil
}

// GetCompiledContent returns the compiled content for BSCP app config file.
func (e *BSCPAppConfigFileEditor) GetCompiledContent(ctx context.Context) (string, error) {
	switch e.acf.Type {
	// Normal 类型，直接从 BSCP 取配置内容，再与 AppConfigFile 中的 OverlayContent 合并
	case AppConfigFileTypeNormal:
		content, err := e.acf.BSCPConfig.FetchContent(ctx)
		if err != nil {
			return "", errors.Wrap(err, "fetch content from BSCP")
		}

		result, err := mergeAppContent(ctx, e.db, e.acf, content, e.acf.OverlayContent)
		if err != nil {
			return "", errors.Wrap(err, "merge content")
		}
		return result, nil

	// Overlay 类型，需要先获取 BaseContent，再从 bscp 取配置内容合并
	case AppConfigFileTypeOverlay:
		provider, err := NewBaseContentProvider(e.db, e.acf)
		if err != nil {
			return "", errors.Wrap(err, "create base content provider")
		}

		info, err := provider.GetInfo(ctx)
		if err != nil {
			return "", errors.Wrap(err, "get base content info")
		}

		overlayContent, err := e.acf.BSCPConfig.FetchContent(ctx)
		if err != nil {
			return "", errors.Wrap(err, "fetch content from BSCP")
		}

		result, err := mergeAppContent(ctx, e.db, e.acf, info.Content, &overlayContent)
		if err != nil {
			return "", errors.Wrap(err, "merge content")
		}

		return result, nil
	}

	return "", errors.Errorf("invalid app config file type: %s", e.acf.Type)
}

var _ AppConfigFileEditor = (*BSCPAppConfigFileEditor)(nil)

// OverlayMergeResult holds the merged content and semantic YAML diff relative to base.
type OverlayMergeResult struct {
	CompiledContent string
	Changes         []yamlutil.Change
}

// MergeOverlayWithDiff reads base once, merges overlayContent into it, and computes YAML
// diff highlights against the same base snapshot. Non-YAML formats or diff failures fall
// back to an empty Changes slice so preview remains available.
func MergeOverlayWithDiff(
	ctx context.Context,
	db *mongo.Database,
	baseFile *AppConfigFile,
	overlayContent string,
) (*OverlayMergeResult, error) {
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

	changes := []yamlutil.Change{}
	if baseFile.GetConfigFormat() == FileFormatYAML {
		diffChanges, diffErr := yamlutil.Diff(baseContent, compiledContent)
		if diffErr != nil {
			logging.WarnAttrs(ctx, "failed to diff overlay merge result", slog.Any("error", diffErr))
		} else {
			changes = diffChanges
		}
	}

	return &OverlayMergeResult{
		CompiledContent: compiledContent,
		Changes:         changes,
	}, nil
}

// mergeAppContent merges overlay into base with the merge strategy of the app which acf belongs to.
func mergeAppContent(
	ctx context.Context,
	db *mongo.Database,
	acf *AppConfigFile,
	base string,
	overlay *string,
) (string, error) {
	if lo.FromPtr(overlay) == "" {
		return base, nil
	}
	strategy, err := resolveMergeStrategy(ctx, db, acf.AppID)
	if err != nil {
		return "", err
	}
	return mergeContent(base, overlay, acf.GetConfigFormat(), strategy)
}

// resolveMergeStrategy returns the YAML merge strategy for the config files of the app, which is
// given by the ConfigFileMerge runtime mod. Apps without the mod (helm, agones, invalid stack) and
// missing apps use the vanilla strategic merge.
func resolveMergeStrategy(ctx context.Context, db *mongo.Database, appID string) (MergeStrategy, error) {
	app, err := store.Of(db, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(appID))
	if errors.Is(err, store.ErrNotFound) {
		return MergeStrategyStrategicMerge, nil
	}
	if err != nil {
		return "", errors.Wrap(err, "get app for merge strategy")
	}
	configFileMerge := mods.Of(app).ConfigFileMerge
	if !configFileMerge.Supported {
		return MergeStrategyStrategicMerge, nil
	}
	return MergeStrategy(configFileMerge.Props.Strategy), nil
}
