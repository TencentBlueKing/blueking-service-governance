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

package polaris

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/mitchellh/mapstructure"
	"github.com/pkg/errors"
	"github.com/tidwall/gjson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/httpcli"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/types"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
)

var (
	// ErrUnauthorized Token 无效或没有写权限。
	ErrUnauthorized = errors.New("polaris token is invalid or has no write permission")
	// ErrServiceNotFound 北极星上不存在对应服务。
	ErrServiceNotFound = errors.New("polaris service not found")
	// errResourceAlreadyExists 北极星返回的通用资源冲突，由具体操作确定冲突的资源。
	errResourceAlreadyExists = errors.New("polaris resource already exists")
)

// ServiceAlreadyExistsError 创建服务时，目标命名空间内已有同名服务。
type ServiceAlreadyExistsError struct {
	Name      string
	Namespace string
	Err       error
}

func (e *ServiceAlreadyExistsError) Error() string {
	return fmt.Sprintf("service %s/%s: %v", e.Namespace, e.Name, e.Err)
}

// Unwrap 保留北极星返回的错误详情。
func (e *ServiceAlreadyExistsError) Unwrap() error { return e.Err }

// Provider implements ServiceProvider for Polaris
type Provider struct {
	httpCli *http.Client
	config  *Config
}

const (
	polarisTokenHeader = "X-Polaris-Token"
	// 北极星 OpenAPI 的 ExistedResource 错误码。
	existedResourceCode = 400201
	// maxUntrustedResponseBytes 访问用户填写的地址时响应体的读取上限
	maxUntrustedResponseBytes = 4 << 20
	// maxUntrustedInfoLen 访问用户填写的地址时错误信息中回显的北极星 info 的最大长度（按字符计）
	maxUntrustedInfoLen = 200
)

// Config represents the Polaris provider configuration
//
// 方案配置只有 baseUrl；Token 与 Untrusted 由调用方按北极星接入点覆盖（见 depservice.WithPlanConfig）
type Config struct {
	BaseURL string `mapstructure:"baseUrl"`
	// Token 北极星 OpenAPI 鉴权 Token，非空时随请求携带 X-Polaris-Token 请求头
	Token string `mapstructure:"token"`
	// Untrusted 地址由用户填写（如空间自建接入点）：使用 httpcli.NewUntrustedClient 访问，
	// 限制响应体大小，错误信息不回显非北极星的响应
	Untrusted bool `mapstructure:"isUntrusted"`
}

// ToMap 转换为方案配置的形式，供 depservice.WithPlanConfig 覆盖方案配置
func (c *Config) ToMap() map[string]any {
	return map[string]any{
		"baseUrl":     c.BaseURL,
		"token":       c.Token,
		"isUntrusted": c.Untrusted,
	}
}

// RemoteService 北极星 GET /naming/v1/services 返回的服务对象。
type RemoteService struct {
	Name       string            `json:"name"`
	Namespace  string            `json:"namespace"`
	Metadata   map[string]string `json:"metadata"`
	Ports      string            `json:"ports"`
	Business   string            `json:"business"`
	Department string            `json:"department"`
	Comment    string            `json:"comment"`
	Owners     string            `json:"owners"`
	Ctime      string            `json:"ctime"`
	Mtime      string            `json:"mtime"`
	Revision   string            `json:"revision"`
	PlatformID string            `json:"platform_id"`
	CmdbMod1   string            `json:"cmdb_mod1"`
	CmdbMod2   string            `json:"cmdb_mod2"`
	CmdbMod3   string            `json:"cmdb_mod3"`
}

// parseConfig parses the plan config into Polaris Config
func parseConfig(planConfig map[string]any) (*Config, error) {
	cfg := new(Config)
	if err := mapstructure.Decode(planConfig, cfg); err != nil {
		return nil, errors.Wrap(err, "decode polaris config")
	}
	if cfg.BaseURL == "" {
		return nil, errors.New("baseUrl is required")
	}
	return cfg, nil
}

// NewProvider creates a new Polaris provider
func NewProvider(planConfig map[string]any) (*Provider, error) {
	cfg, err := parseConfig(planConfig)
	if err != nil {
		return nil, err
	}

	httpCli := &http.Client{Transport: httpcli.NewTransport()}
	if cfg.Untrusted {
		httpCli = httpcli.NewUntrustedClient(httpcli.AddressPolicy{})
	}
	httpCli.Timeout = 30 * time.Second
	return &Provider{httpCli: httpCli, config: cfg}, nil
}

// CreateInstance creates a Polaris service instance
func (p *Provider) CreateInstance(
	ctx context.Context,
	_ string,
	_ *types.ServicePlanConfig,
	params types.ProvisionParams,
) (*types.CreateInstanceResult, error) {
	createParams, ok := params.(*CreateParams)
	if !ok {
		return nil, errors.New("invalid params type, expected *polaris.CreateParams")
	}
	if err := createParams.Validate(); err != nil {
		return nil, errors.Wrap(err, "validate polaris create params")
	}

	token, err := p.createService(
		ctx,
		createParams.PolarisName,
		createParams.PolarisNamespace,
		createParams.Owners,
		createParams.Metadata,
	)
	if err != nil {
		metrics.DepservicePolarisFailed("create")
		return nil, errors.Wrap(err, "create polaris service")
	}

	instConfigMap, err := types.ToMap(&InstConfig{
		PolarisName:      createParams.PolarisName,
		PolarisNamespace: createParams.PolarisNamespace,
		Token:            token,
		AccessPointID:    createParams.AccessPointID,
	})
	if err != nil {
		return nil, errors.Wrap(err, "marshal inst config")
	}

	credentialsMap, err := types.ToMap(&Credentials{Token: token})
	if err != nil {
		return nil, errors.Wrap(err, "marshal credentials")
	}

	return &types.CreateInstanceResult{
		InstConfig:  instConfigMap,
		Credentials: credentialsMap,
	}, nil
}

// UpdateInstance 更新 Polaris 服务实例，同步完成。
func (p *Provider) UpdateInstance(
	ctx context.Context,
	_ string,
	_ *types.ServicePlanConfig,
	instConfig map[string]any,
	params types.ProvisionParams,
) error {
	updateParams, ok := params.(*UpdateParams)
	if !ok {
		return errors.New("invalid params type, expected *polaris.UpdateParams")
	}
	if err := updateParams.Validate(); err != nil {
		return errors.Wrap(err, "validate polaris update params")
	}

	instCfg, err := ParseInstConfig(instConfig)
	if err != nil {
		return errors.Wrap(err, "parse polaris inst config")
	}
	if err = instCfg.Validate(); err != nil {
		return errors.Wrap(err, "validate polaris inst config")
	}

	updateMetadata := len(updateParams.Metadata) > 0 || len(updateParams.MetadataKeysToDelete) > 0
	var metadata map[string]string
	if updateMetadata {
		existing, getErr := p.getServiceMetadata(ctx, instCfg.PolarisName, instCfg.PolarisNamespace)
		if getErr != nil {
			metrics.DepservicePolarisFailed("update")
			return errors.Wrap(getErr, "get polaris service metadata")
		}
		metadata = mergeServiceMetadata(existing, updateParams.Metadata, updateParams.MetadataKeysToDelete)
	}

	if err = p.updateService(
		ctx,
		instCfg.PolarisName,
		instCfg.PolarisNamespace,
		instCfg.Token,
		updateParams.Owners,
		metadata,
		updateMetadata,
	); err != nil {
		metrics.DepservicePolarisFailed("update")
		return errors.Wrap(err, "update polaris service")
	}
	return nil
}

// DeleteInstance 删除 Polaris 服务实例，同步完成。
//
// 若实例配置不完整（例如仍处于 provisioning、尚未写出 polaris 资源标识），
// 视为外部资源不存在，直接返回成功，由 Manager 删除本地记录。
func (p *Provider) DeleteInstance(
	ctx context.Context,
	_ string,
	_ *types.ServicePlanConfig,
	instConfig map[string]any,
) (*types.DeleteInstanceResult, error) {
	instCfg, err := ParseInstConfig(instConfig)
	if err != nil {
		return nil, errors.Wrap(err, "parse polaris inst config")
	}
	// 配置不完整视为外部资源不存在，跳过 Polaris 调用（幂等删除）
	if err = instCfg.Validate(); err != nil {
		//nolint:nilerr // intentional: incomplete config means nothing to delete remotely
		return &types.DeleteInstanceResult{}, nil
	}
	if err = p.deleteService(ctx, instCfg.PolarisName, instCfg.PolarisNamespace, instCfg.Token); err != nil {
		metrics.DepservicePolarisFailed("delete")
		return nil, err
	}
	return &types.DeleteInstanceResult{}, nil
}

// createService calls Polaris API to create a service
func (p *Provider) createService(
	ctx context.Context,
	name, namespace, owners string,
	metadata map[string]string,
) (string, error) {
	item := map[string]any{
		"name":      name,
		"namespace": namespace,
		"owners":    owners,
	}
	if len(metadata) > 0 {
		item["metadata"] = metadata
	}

	respBody, err := p.doRequest(ctx, http.MethodPost, "/naming/v1/services", []map[string]any{item})
	if errors.Is(err, errResourceAlreadyExists) {
		return "", &ServiceAlreadyExistsError{Name: name, Namespace: namespace, Err: err}
	}
	if err != nil {
		return "", err
	}

	tokenField := gjson.GetBytes(respBody, "responses.0.service.token")
	if !tokenField.Exists() {
		return "", errors.New("token not found in response")
	}

	return tokenField.String(), nil
}

// updateService calls Polaris API to update a service.
// includeMetadata 为 true 时带上 metadata（空 map 也会下发，以便清空）。
func (p *Provider) updateService(
	ctx context.Context,
	name, namespace, token, owners string,
	metadata map[string]string,
	updateMetadata bool,
) error {
	item := map[string]any{
		"name":      name,
		"namespace": namespace,
		"token":     token,
	}
	if owners != "" {
		item["owners"] = owners
	}
	if updateMetadata {
		if metadata == nil {
			metadata = map[string]string{}
		}
		item["metadata"] = metadata
	}

	_, err := p.doRequest(ctx, http.MethodPut, "/naming/v1/services", []map[string]any{item})
	return err
}

// GetAndValidateService 拉取北极星线上服务并验证 Token 是否合法，不会实际修改服务内容
func (p *Provider) GetAndValidateService(ctx context.Context, name, namespace, token string) (*RemoteService, error) {
	if token == "" {
		return nil, errors.New("token is required")
	}
	svc, err := p.GetService(ctx, name, namespace)
	if err != nil {
		return nil, err
	}
	if err = p.updateService(ctx, name, namespace, token, "", nil, false); err != nil {
		return nil, errors.Wrap(err, "verify polaris token")
	}
	return svc, nil
}

// GetService 只读查询北极星服务完整对象，不校验 Token。
func (p *Provider) GetService(ctx context.Context, name, namespace string) (*RemoteService, error) {
	if name == "" || namespace == "" {
		return nil, errors.New("name and namespace are required")
	}
	query := url.Values{}
	query.Set("name", name)
	query.Set("namespace", namespace)
	query.Set("offset", "0")
	query.Set("limit", "10")

	respBody, err := p.doRequest(ctx, http.MethodGet, "/naming/v1/services?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	return parseMatchingService(respBody, name, namespace)
}

// getServiceMetadata 查询北极星服务当前 metadata，供更新时合并。
func (p *Provider) getServiceMetadata(ctx context.Context, name, namespace string) (map[string]string, error) {
	svc, err := p.GetService(ctx, name, namespace)
	if err != nil {
		return nil, err
	}
	if svc.Metadata == nil {
		return map[string]string{}, nil
	}
	return svc.Metadata, nil
}

// deleteService calls Polaris API to delete a service
func (p *Provider) deleteService(ctx context.Context, name, namespace, token string) error {
	reqBody := []map[string]any{
		{
			"name":      name,
			"namespace": namespace,
			"token":     token,
		},
	}

	_, err := p.doRequest(ctx, http.MethodPost, "/naming/v1/services/delete", reqBody)
	return err
}

// doRequest performs HTTP request to Polaris API
func (p *Provider) doRequest(ctx context.Context, method, path string, body any) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, errors.Wrap(err, "marshal request body")
		}
		reqBody = bytes.NewBuffer(jsonBody)
	}

	reqURL := p.config.BaseURL + path
	req, err := http.NewRequestWithContext(ctx, method, reqURL, reqBody)
	if err != nil {
		return nil, errors.Wrap(err, "create request")
	}

	req.Header.Set("Content-Type", "application/json")
	if p.config.Token != "" {
		req.Header.Set(polarisTokenHeader, p.config.Token)
	}

	resp, err := p.httpCli.Do(req)
	if err != nil {
		return nil, errors.Wrap(err, "do request")
	}
	defer resp.Body.Close() // nolint

	var bodyReader io.Reader = resp.Body
	if p.config.Untrusted {
		bodyReader = io.LimitReader(resp.Body, maxUntrustedResponseBytes)
	}
	respBody, err := io.ReadAll(bodyReader)
	if err != nil {
		return nil, errors.Wrap(err, "read response body")
	}

	if resp.StatusCode != http.StatusOK {
		return nil, p.apiError(resp.StatusCode, respBody)
	}
	return respBody, nil
}

// apiError 把北极星的非 200 响应转换为错误，区分鉴权失败和资源冲突。
func (p *Provider) apiError(status int, body []byte) error {
	text := p.apiErrorText(status, body)
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return errors.Wrap(ErrUnauthorized, text)
	case http.StatusBadRequest, http.StatusConflict:
		if p.resourceAlreadyExists(body) {
			return errors.Wrap(errResourceAlreadyExists, text)
		}
	}
	return errors.New(text)
}

// resourceAlreadyExists 同时检查批量写入接口的整体错误码和单项错误码，每次请求只写入一个服务。
func (p *Provider) resourceAlreadyExists(body []byte) bool {
	if !gjson.ValidBytes(body) {
		return false
	}
	code := gjson.GetBytes(body, "code")
	if p.config.Untrusted && code.Type != gjson.Number {
		return false
	}
	itemCode := gjson.GetBytes(body, "responses.0.code")
	if code.Exists() || itemCode.Exists() {
		return code.Int() == existedResourceCode || itemCode.Int() == existedResourceCode
	}
	// 兼容只返回 info 的接入点，避免覆盖其他明确的错误码。
	return gjson.GetBytes(body, "info").String() == "existed resource"
}

// apiErrorText 北极星请求失败时的错误信息。
//
// 地址由用户填写时可能指向内网的其他服务，不是北极星的响应时不回显响应体，避免通过错误信息读取内网内容
func (p *Provider) apiErrorText(status int, body []byte) string {
	if p.config.Untrusted {
		code := gjson.GetBytes(body, "code")
		if !gjson.ValidBytes(body) || code.Type != gjson.Number {
			return fmt.Sprintf("polaris api error: status %d, not a polaris response", status)
		}
		info := []rune(gjson.GetBytes(body, "info").String())
		if len(info) > maxUntrustedInfoLen {
			info = append(info[:maxUntrustedInfoLen], []rune("...")...)
		}
		return fmt.Sprintf("polaris api error: status %d, code %d, info %s", status, code.Int(), string(info))
	}
	if info := gjson.GetBytes(body, "info"); info.Exists() && info.String() != "" {
		return "polaris api error: " + info.String()
	}
	return fmt.Sprintf("polaris api error: status %d, body: %s", status, string(body))
}

func parseMatchingService(respBody []byte, name, namespace string) (*RemoteService, error) {
	services := gjson.GetBytes(respBody, "services")
	if !services.IsArray() {
		return nil, errors.New("invalid polaris services response")
	}
	for _, svc := range services.Array() {
		if svc.Get("name").String() != name || svc.Get("namespace").String() != namespace {
			continue
		}
		var parsed RemoteService
		if err := json.Unmarshal([]byte(svc.Raw), &parsed); err != nil {
			return nil, errors.Wrap(err, "decode polaris service")
		}
		if parsed.Metadata == nil {
			parsed.Metadata = map[string]string{}
		}
		return &parsed, nil
	}
	return nil, ErrServiceNotFound
}

// mergeServiceMetadata 以 existing 为底，先写入 overlay，再删除指定键。
func mergeServiceMetadata(existing, overlay map[string]string, deleteKeys []string) map[string]string {
	merged := make(map[string]string, len(existing)+len(overlay))
	for k, v := range existing {
		merged[k] = v
	}
	for k, v := range overlay {
		merged[k] = v
	}
	for _, k := range deleteKeys {
		delete(merged, k)
	}
	return merged
}
