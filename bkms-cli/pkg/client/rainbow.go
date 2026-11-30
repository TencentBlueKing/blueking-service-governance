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

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// RainbowTConfOutput 应用的七彩石入口（页面地址）。
type RainbowTConfOutput struct {
	// URL 七彩石页面地址，未配置时为空
	URL string `json:"url" yaml:"url"`
	// Updater 最近修改人，未配置时为空
	Updater string `json:"updater" yaml:"updater"`
	// UpdatedAt 最近修改时间，未配置时为 null
	UpdatedAt *string `json:"updatedAt" yaml:"updatedAt"`
}

// RainbowTConfRespData 获取 / 设置七彩石入口的响应数据。
type RainbowTConfRespData struct {
	Data *RainbowTConfOutput `json:"data"`
}

// PutRainbowTConfBody 设置七彩石入口的请求体。
type PutRainbowTConfBody struct {
	// URL 七彩石页面地址
	URL string `json:"url"`
}

// GetRainbowTConf 获取应用的七彩石入口，未配置时返回的 URL 为空。
func (c *SvcBasedClient) GetRainbowTConf(ctx context.Context, appID string) (*RainbowTConfOutput, error) {
	var respData RainbowTConfRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/rainbow-tconf", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get rainbow tconf")
	}

	return respData.Data, nil
}

// SetRainbowTConf 设置应用的七彩石入口（首次配置或修改）。
func (c *SvcBasedClient) SetRainbowTConf(ctx context.Context, appID, rawURL string) (*RainbowTConfOutput, error) {
	var respData RainbowTConfRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/rainbow-tconf", url.PathEscape(appID))

	resp, err := c.cli.R().
		SetContext(ctx).
		SetBody(PutRainbowTConfBody{URL: rawURL}).
		SetResult(&respData).
		Put(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "set rainbow tconf")
	}

	return respData.Data, nil
}

// DisableRainbowTConf 删除应用的七彩石入口，应用回到未配置状态（幂等）。
func (c *SvcBasedClient) DisableRainbowTConf(ctx context.Context, appID string) error {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/rainbow-tconf", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "disable rainbow tconf")
	}

	return nil
}
