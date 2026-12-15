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

package bkci

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"text/template"

	"github.com/Masterminds/semver/v3"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const (
	// 默认流水线构建镜像 Code。构建机是 DOCKER 类型，镜像来自蓝盾镜像商店
	defaultPipelineBuilderImageCode = "bkci"
	// 默认流水线构建镜像版本
	defaultPipelineBuilderImageVersion = "1.*"

	pipelineTmplCtxKeyImageCode           = "builderImageCode"
	pipelineTmplCtxKeyImageVersion        = "builderImageVersion"
	pipelineTmplCtxKeyBaseImageHost       = "baseImageRegistryHost"
	pipelineTmplCtxKeyBaseImageCredential = "baseImageCredentialID" // #nosec G101 -- 模板字段名
	// 实例期字段 key；模板侧用 [[ `[[ .xxx ]]` ]] 自逃逸，Reload 不消费这些 key
	pipelineTmplCtxKeyAppID        = "appID"
	pipelineTmplCtxKeyCallbackURL  = "callbackURL"
	pipelineTmplCtxKeyCredentialID = "credentialID" // #nosec G101
)

// PipelineTemplatesReloader 负责将本地目录下的流水线模板重新加载到数据库
type PipelineTemplatesReloader struct {
	cfg       *config.Config
	tmplStore *PipelineTemplateStore
}

// newPipelineTemplatesReloader 创建 PipelineTemplatesReloader
func newPipelineTemplatesReloader(cfg *config.Config, tmplStore *PipelineTemplateStore) *PipelineTemplatesReloader {
	return &PipelineTemplatesReloader{cfg: cfg, tmplStore: tmplStore}
}

// Reload 重新加载流水线模板到数据库
// 注意：目前 Reload 不会删除已加载的场景模板
func (r *PipelineTemplatesReloader) Reload(ctx context.Context) error {
	if r.cfg == nil {
		return errors.New("config uninitialized, cannot reload pipeline templates")
	}
	tmplDir := r.cfg.BKCI.PipelineTmpl.BaseDir
	// 如果没有指定流水线模板目录，则跳过
	if tmplDir == "" {
		log.Warn(ctx, "bkci pipeline template directory is not set, skip reload pipeline templates")
		return nil
	}

	// 读取目录中的所有文件
	files, err := os.ReadDir(tmplDir)
	if err != nil {
		return errors.Wrapf(err, "read dir %s", tmplDir)
	}

	renderContext := r.buildRenderContext()
	for _, file := range files {
		// 如果不是 json 格式的则跳过
		if file.IsDir() || filepath.Ext(file.Name()) != ".json" {
			continue
		}
		if err = r.reloadOne(ctx, tmplDir, file.Name(), renderContext); err != nil {
			return err
		}
	}
	return nil
}

// buildRenderContext 构造流水线模板的渲染上下文（仅全局字段；实例期占位由模板自逃逸保留）
func (r *PipelineTemplatesReloader) buildRenderContext() map[string]any {
	imageCode := defaultPipelineBuilderImageCode
	imageVersion := defaultPipelineBuilderImageVersion
	var baseImageHost string
	if r.cfg != nil {
		imageCode = cmp.Or(r.cfg.BKCI.PipelineTmpl.BuilderImageCode, defaultPipelineBuilderImageCode)
		imageVersion = cmp.Or(r.cfg.BKCI.PipelineTmpl.BuilderImageVersion, defaultPipelineBuilderImageVersion)
		baseImageHost = r.cfg.ImageBuild.BaseImageRegistry.Host
	}

	// 将允许的主机和凭证 ID 固定在模板中，脚本登录前核对本次构建传入的参数
	return map[string]any{
		pipelineTmplCtxKeyImageCode:           imageCode,
		pipelineTmplCtxKeyImageVersion:        imageVersion,
		pipelineTmplCtxKeyBaseImageHost:       baseImageHost,
		pipelineTmplCtxKeyBaseImageCredential: BuildBaseImageCredentialID(baseImageHost),
	}
}

// reloadOne 加载单个流水线模板文件
func (r *PipelineTemplatesReloader) reloadOne(
	ctx context.Context, tmplDir, filename string, renderContext map[string]any,
) error {
	rawData, err := os.ReadFile(filepath.Join(tmplDir, filename))
	if err != nil {
		return errors.Wrapf(err, "read file %s", filename)
	}

	renderedData, err := renderPipelineTemplate(filename, rawData, renderContext)
	if err != nil {
		return err
	}

	var tmpl PipelineTemplate
	if err = json.Unmarshal(renderedData, &tmpl); err != nil {
		return errors.Wrapf(err, "unmarshal pipeline template file %s", filename)
	}
	if err = r.validateVersion(&tmpl); err != nil {
		return errors.Wrapf(err, "validate pipeline template file %s", filename)
	}

	pipelineTmplInfo := fmt.Sprintf("pipeline template %s (id: %s, type: %s)", tmpl.Name, tmpl.ID, tmpl.Type)
	if _, err = r.tmplStore.Upsert(ctx, &tmpl, ByType(tmpl.Type)); err != nil {
		return errors.Wrapf(err, "upsert %s", pipelineTmplInfo)
	}
	log.Infof(ctx, "load %s success", pipelineTmplInfo)
	return nil
}

// validateVersion 校验流水线模板的 semver 版本是否合法
func (r *PipelineTemplatesReloader) validateVersion(tmpl *PipelineTemplate) error {
	if tmpl.Version == "" {
		return errors.Errorf("pipeline template type %s missing version", tmpl.Type)
	}
	if _, err := semver.StrictNewVersion(tmpl.Version); err != nil {
		return errors.Wrapf(err, "pipeline template type %s has invalid version %s", tmpl.Type, tmpl.Version)
	}
	return nil
}

// renderPipelineTemplate 用 [[ ]] 分隔符渲染流水线模板 JSON（包级函数供 Reload 与 Ensure 共用）
//
// 实例期字段在资产中写成 [[ `[[ .callbackURL ]]` ]] 等形式自逃逸：Reload 展开为占位文本，
// TriggerPipelineManager.Ensure 再填真实值；missingkey=error 避免拼错全局字段时静默落空
func renderPipelineTemplate(name string, rawData []byte, renderContext map[string]any) ([]byte, error) {
	tmpl, err := template.New(name).
		Option("missingkey=error").
		Delims("[[", "]]").
		Parse(string(rawData))
	if err != nil {
		return nil, errors.Wrapf(err, "parse pipeline template %s", name)
	}

	var buf bytes.Buffer
	if err = tmpl.Execute(&buf, renderContext); err != nil {
		return nil, errors.Wrapf(err, "render pipeline template %s", name)
	}
	return buf.Bytes(), nil
}

// ReloadPipelineTemplates 重新加载流水线模板到数据库
func ReloadPipelineTemplates(ctx context.Context, db *mongo.Database) error {
	return newPipelineTemplatesReloader(config.G, store.Of(db, PipelineTemplateMeta)).Reload(ctx)
}
