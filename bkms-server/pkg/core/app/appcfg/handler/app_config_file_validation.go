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

package handler

import (
	"context"
	"errors"

	pkgerrors "github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"gopkg.in/yaml.v3"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
)

// validateAndGetAppConfigFile 检查应用在全部环境中的权限并加载其下的配置文件
func (h *Handler) validateAndGetAppConfigFile(
	ctx context.Context,
	appID string,
	id string,
	permType perm.Type,
) (*bkmsapp.Application, *appcfg.AppConfigFile, error) {
	app, err := perm.ValidateAppInAllEnvs(ctx, h.registry, appID, permType)
	if err != nil {
		return nil, nil, err
	}

	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, nil, bkerrs.Wrap(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid config file ID"))
	}
	acf, err := h.configFiles().GetByID(ctx, oid)
	if err != nil {
		return nil, nil, pkgerrors.Wrap(err, "getting config file")
	}
	// 文件必须属于路径中的应用，否则可借 A 应用的权限操作 B 应用的文件
	if acf.AppID != app.ID {
		return nil, nil, bkerrs.New(bkerrs.ErrCodeNotFound, i18n.Msg("app config file not found"))
	}
	return app, acf, nil
}

func (h *Handler) validateBaseAppConfigFileID(
	ctx context.Context,
	appID string,
	fileType string,
	baseID string,
) (*bson.ObjectID, error) {
	if appcfg.AppConfigFileType(fileType) != appcfg.AppConfigFileTypeOverlay {
		return nil, nil
	}
	if baseID == "" {
		return nil, errors.New("baseAppConfigFileID is required for overlay type")
	}

	baseObjID, err := bson.ObjectIDFromHex(baseID)
	if err != nil {
		return nil, pkgerrors.Wrap(err, "invalid baseAppConfigFileID")
	}
	obj, err := h.configFiles().GetByID(ctx, baseObjID)
	if err != nil {
		return nil, pkgerrors.Wrap(err, "getting the base app config file")
	}
	if obj.Type != appcfg.AppConfigFileTypeNormal {
		return nil, errors.New("base app config file must be of type 'normal'")
	}
	if obj.AppID != appID {
		return nil, errors.New("base app config file does not belong to the app")
	}
	return &obj.ID, nil
}

func (h *Handler) validateBSCPConfig(
	ctx context.Context,
	sourceType appcfg.ContentSourceType,
	cfg *slz.BSCPAppConfigFileConfig,
	fileFormat appcfg.FileFormat,
) (*appcfg.BSCPConfig, error) {
	var ref *appcfg.BSCPConfig
	if cfg != nil {
		ref = &appcfg.BSCPConfig{BizID: cfg.BizID, ServiceID: cfg.ServiceID, ConfigID: cfg.ID}
	}
	return appcfg.ResolveBSCPConfig(ctx, sourceType, ref, fileFormat)
}

func validateFileContent(content string, format appcfg.FileFormat) error {
	if content == "" {
		return nil
	}

	var output any
	if err := yaml.Unmarshal([]byte(content), &output); err != nil {
		return pkgerrors.Wrap(err, "values file content is not valid yaml")
	}
	return nil
}
