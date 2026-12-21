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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"

	"github.com/pkg/errors"

	bkcierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/errs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
)

const (
	baseImageCredentialPrefix  = "bkms_base_" // #nosec G101 -- 蓝盾凭证 ID 前缀，不含账密
	baseImageHostDigestBytes   = 12
	baseImageCredentialDescFmt = "bkms base image credential (read-only) for registry %s" // #nosec G101 -- 蓝盾凭证备注
)

// BuildBaseImageCredentialID 项目登记与内置构建参数共用同一 ID，切换主机时不复用原凭证
func BuildBaseImageCredentialID(host string) string {
	if host == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(host))
	return baseImageCredentialPrefix + hex.EncodeToString(sum[:baseImageHostDigestBytes])
}

// ensureBaseImageCredential 仅在首次下发官方源时登记，已存在的凭证不覆盖、不轮换
func (m *PipelineManager) ensureBaseImageCredential(
	ctx context.Context, client bkci.Client, tmpl *PipelineTemplate, projectCode, appliedHost string,
) error {
	host := tmpl.BaseImageRegistryHost
	if tmpl.Type != string(PipelineTypeDockerfile) || host == "" || host == appliedHost {
		return nil
	}

	// 滚动发布时模板和当前进程可能来自不同配置，不能跨主机登记账号
	if config.G == nil || config.G.ImageBuild.BaseImageRegistry.Host != host {
		return errors.Errorf("base image registry %s does not match server config for project %s", host, projectCode)
	}

	id := BuildBaseImageCredentialID(host)
	exists, err := client.CredentialExists(ctx, projectCode, id)
	if err != nil {
		return errors.Wrapf(err, "check base image credential %s in project %s", id, projectCode)
	}

	if exists {
		return nil
	}

	cfg := config.G.ImageBuild.BaseImageRegistry
	desc := fmt.Sprintf(baseImageCredentialDescFmt, host)
	err = client.CreateCredential(ctx, projectCode, id, desc, cfg.Username, cfg.Password)
	if err == nil {
		return nil
	}

	// 仅登记凭证时明确返回的 403 能提示用户联系项目管理员
	var apiErr *bkci.APIError
	if errors.As(err, &apiErr) && apiErr.HTTPStatus == http.StatusForbidden {
		return errors.Wrapf(
			bkcierrs.ErrBaseImageCredentialDenied,
			"project %s, request %s",
			projectCode,
			apiErr.RequestID,
		)
	}

	// 并发首建或响应丢失时只复查一次，不删除或重写另一请求已创建的凭证
	if ready, checkErr := client.CredentialExists(ctx, projectCode, id); checkErr == nil && ready {
		return nil
	}

	return errors.Wrapf(err, "create base image credential %s in project %s", id, projectCode)
}
