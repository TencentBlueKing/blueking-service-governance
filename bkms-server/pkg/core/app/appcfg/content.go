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
	"path"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// ErrNoConfigFileFound is returned when no config file is found for the given criteria.
var ErrNoConfigFileFound = errors.New("no config file found")

// ErrMultipleFrameworkConfigFiles is returned when more than one framework config file is found for an app.
var ErrMultipleFrameworkConfigFiles = errors.New("multiple framework config files found")

// MountableFile 可挂载到容器的配置文件，包含文件名、挂载目录和编译后最终内容。
type MountableFile struct {
	// Name 配置文件名，对应 AppConfigFileDef.Name。
	Name string
	// MountDir 容器内挂载目录。plain 与 trpc/taf 框架文件都取自 def。
	// Helm values 没有挂载目录，此字段为空。
	MountDir string
	// Content 经 overlay/overwrite 策略编译后的最终文件内容。
	Content string
	// EnableEnvVarRender 是否启用环境变量渲染
	EnableEnvVarRender bool
}

// MountableFileProvider 提供环境级可挂载配置文件的解析能力，workload 层通过该接口获取最终要挂载到容器的文件信息。
type MountableFileProvider interface {
	// GetFrameworkMountableFile 获取 framework 类型的可挂载文件（单条）。
	GetFrameworkMountableFile(ctx context.Context, appID, envName string) (*MountableFile, error)
	// ListPlainMountableFiles 获取 plain 类型的可挂载文件（可能多条）。
	ListPlainMountableFiles(ctx context.Context, appID, envName string) ([]MountableFile, error)
}

// NewMountableFileProvider 构造一个 MountableFileProvider 实例。
func NewMountableFileProvider(db *mongo.Database) MountableFileProvider {
	return NewAppConfigFileService(db)
}

// NormalizeMountDir 把挂载目录收成唯一索引可比较的形式。
// 空字符串保持为空。非空时用 path.Clean，去掉末尾斜杠并解析 . 和 ..。
func NormalizeMountDir(dir string) string {
	if dir == "" {
		return ""
	}
	return path.Clean(dir)
}

// GetFrameworkMountableFile 获取应用在指定环境下生效的框架可挂载文件。
func (s *AppCfgFileDefService) GetFrameworkMountableFile(
	ctx context.Context,
	appID, envName string,
) (*MountableFile, error) {
	items, err := s.listEffectiveContents(ctx, appID, envName, ConfigKindFramework)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, ErrNoConfigFileFound
	}
	// framework 类型约束为单条 def，多条时视为数据异常并报错。
	if len(items) > 1 {
		return nil, errors.Wrapf(ErrMultipleFrameworkConfigFiles, "app %s env %s", appID, envName)
	}
	return &items[0], nil
}

// ListPlainMountableFiles 获取应用在指定环境下生效的所有 plain 可挂载文件。
func (s *AppCfgFileDefService) ListPlainMountableFiles(
	ctx context.Context,
	appID, envName string,
) ([]MountableFile, error) {
	return s.listEffectiveContents(ctx, appID, envName, ConfigKindPlain)
}

// listEffectiveContents 获取指定应用在目标环境下实际生效的配置文件内容。
func (s *AppCfgFileDefService) listEffectiveContents(
	ctx context.Context,
	appID, envName string,
	configKind ConfigKind,
) ([]MountableFile, error) {
	// fileGroup 将同一 def 下的默认文件与环境实例文件配对，供后续逐组编译最终内容。
	type fileGroup struct {
		defaultFile *AppConfigFile // envName=__default__ 的基础文件
		envFile     *AppConfigFile // 目标环境的独立实例，nil 表示未创建
	}

	// 1. 按 configKind 查 def 列表
	defs, err := ListDefsByApp(ctx, s.DefStore, appID, DefFilterConfigKind(configKind))
	if err != nil {
		return nil, errors.Wrapf(err, "list %s defs for app %s", configKind, appID)
	}
	if len(defs) == 0 {
		return nil, nil
	}

	defIDs := make([]bson.ObjectID, 0, len(defs))
	for _, d := range defs {
		defIDs = append(defIDs, d.ID)
	}

	// 2. 查默认文件 + 目标环境文件
	envNames := []AcfListOption{AcfFilterDefIDs(defIDs)}
	configFiles, err := ListFiles(ctx, s.FileStore, appID, envNames...)
	if err != nil {
		return nil, errors.Wrapf(err, "list %s config files for app %s", configKind, appID)
	}

	// 3. 按 def 分组：默认文件 + 环境实例
	groups := make(map[string]*fileGroup)
	for i := range configFiles {
		f := &configFiles[i]
		defHex := f.DefID.Hex()
		g, ok := groups[defHex]
		if !ok {
			g = &fileGroup{}
			groups[defHex] = g
		}
		switch f.EnvName {
		case EnvNameDefault:
			g.defaultFile = f
		case envName:
			g.envFile = f
		}
	}

	// 4. 解析每个 def 的生效内容
	result := make([]MountableFile, 0, len(defs))
	for _, def := range defs {
		policy, pErr := s.policyFor(def.ConfigKind)
		if pErr != nil {
			continue
		}
		if !policy.IsEffectiveForEnv(&def, envName) {
			continue
		}

		g := groups[def.ID.Hex()]
		if g == nil || g.defaultFile == nil {
			continue
		}

		item, itemErr := s.buildEffectiveContentItem(ctx, def, envName, g.defaultFile, g.envFile)
		if itemErr != nil {
			return nil, itemErr
		}
		result = append(result, item)
	}
	return result, nil
}

func (s *AppCfgFileDefService) buildEffectiveContentItem(
	ctx context.Context,
	def AppConfigFileDef,
	envName string,
	defaultFile, envFile *AppConfigFile,
) (MountableFile, error) {
	targetFile := defaultFile
	if envFile != nil {
		targetFile = envFile
	}

	editor, err := NewAppConfigFileEditor(s.db, targetFile)
	if err != nil {
		return MountableFile{}, errors.Wrapf(err, "creating editor for def %s", def.ID.Hex())
	}
	content, err := editor.GetCompiledContent(ctx)
	if err != nil {
		return MountableFile{}, errors.Wrapf(err, "compiling content for def %s env %s", def.ID.Hex(), envName)
	}

	return MountableFile{
		Name:               def.Name,
		MountDir:           def.MountDir,
		Content:            content,
		EnableEnvVarRender: def.EnableEnvVarRender,
	}, nil
}
