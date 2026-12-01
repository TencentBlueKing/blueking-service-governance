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
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/version"
)

const (
	// portForwardPingInterval 心跳发送间隔，需小于中间代理的空闲超时（通常 60s）。
	portForwardPingInterval = 25 * time.Second
	// portForwardPingTimeout 等待 pong 响应的超时时间。
	portForwardPingTimeout = 10 * time.Second
)

// portForwardNetConn 包装 websocket.NetConn，提供心跳探测和生命周期管理。
type portForwardNetConn struct {
	net.Conn
	cancel    func()
	wsConn    *websocket.Conn
	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
}

// CheckPortForwardPermission 预检 port-forward 权限。
// 通过普通 HTTP GET 请求 port-forward 接口，server 端在 WebSocket 升级前会执行权限校验。
// 如果返回 403 则说明无权限；其他错误码（如 400 WebSocket upgrade required）说明权限通过。
func (c *SvcBasedClient) CheckPortForwardPermission(
	ctx context.Context,
	appID, envName, instanceID string,
	remotePort, localPort int,
) error {
	path, query := portForwardConnectPath(appID, envName, instanceID, remotePort, localPort)

	resp, err := c.cli.R().SetContext(ctx).SetQueryParamsFromValues(query).Get(path)
	if err != nil {
		return errors.Wrap(err, "check port-forward permission")
	}

	// 403 表示权限校验不通过
	if resp.StatusCode() == http.StatusForbidden {
		return errors.New(withTraceID(
			"port-forward permission denied: "+ExtractServerErrorFromBytes(resp.Body()),
			resp.Header().Get("X-Trace-Id"),
		))
	}

	// 其他非 2xx 状态码中，400 通常是 WebSocket 升级失败（权限已通过），视为正常
	// 只有 403 才是真正的权限拒绝
	return nil
}

// OpenPortForwardTunnel 打开应用实例端口转发 WebSocket 隧道。
func (c *SvcBasedClient) OpenPortForwardTunnel(
	ctx context.Context,
	appID, envName string,
	opts PortForwardTunnelOptions,
) (io.ReadWriteCloser, error) {
	path, query := portForwardConnectPath(appID, envName, opts.InstanceID, opts.RemotePort, opts.LocalPort)

	conn, err := c.dialWebSocket(ctx, path, query)
	if err != nil {
		return nil, errors.Wrap(err, "open port-forward tunnel")
	}

	// 使用独立 context 控制连接生命周期，由 Close() 触发取消。
	connCtx, connCancel := context.WithCancel(context.Background())
	tunnelConn := websocket.NetConn(connCtx, conn, websocket.MessageBinary)

	pfc := &portForwardNetConn{
		Conn:   tunnelConn,
		cancel: connCancel,
		wsConn: conn,
		done:   make(chan struct{}),
	}
	// 心跳探测 CLI↔Server 连接存活，超时则主动关闭。
	go pfc.keepAlive(connCtx)
	return pfc, nil
}

// dialWebSocket 拨号建立 WebSocket 连接
func (c *SvcBasedClient) dialWebSocket(
	ctx context.Context,
	path string,
	query url.Values,
) (*websocket.Conn, error) {
	wsURL, err := c.buildWebSocketURL(path, query)
	if err != nil {
		return nil, err
	}

	// 复用 resty client 中已配置的 Authorization header。
	header := http.Header{}
	if auth := c.cli.Header.Get("Authorization"); auth != "" {
		header.Set("Authorization", auth)
	}
	header.Set("User-Agent", version.UserAgent())

	conn, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: header,
	})
	if err != nil {
		if resp != nil {
			msg := fmt.Sprintf("%s (HTTP %s)", ExtractServerError(resp), resp.Status)
			return nil, errors.New(withTraceID(msg, resp.Header.Get("X-Trace-Id")))
		}
		return nil, errors.Wrap(err, "websocket dial")
	}
	return conn, nil
}

// ExtractServerError 从 HTTP 响应体中提取 Server 端返回的错误信息。
// FIXME: CLI 错误提取应该是公共功能，后续需要给所有 API 请求方法都加上统一的错误解析。
func ExtractServerError(resp *http.Response) string {
	if resp.Body == nil {
		return "server error"
	}
	defer resp.Body.Close()
	// websocket.Dial 失败时只保留响应体的前 1024 字节，超出部分已被丢弃
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if err != nil || len(body) == 0 {
		return "server error"
	}
	return ExtractServerErrorFromBytes(body)
}

// ExtractServerErrorFromBytes 从响应体字节中提取 Server 端返回的错误信息。
// details 中有字段级校验结果、内部错误的根因等，message 不包含这些内容，需一并返回
func ExtractServerErrorFromBytes(body []byte) string {
	if len(body) == 0 {
		return "server error"
	}
	var errResp struct {
		Error struct {
			Message string `json:"message"`
			Details []struct {
				Message string `json:"message"`
			} `json:"details"`
		} `json:"error"`
	}
	if jsonErr := json.Unmarshal(body, &errResp); jsonErr != nil || errResp.Error.Message == "" {
		return strings.TrimSpace(string(body))
	}
	details := make([]string, 0, len(errResp.Error.Details))
	for _, d := range errResp.Error.Details {
		if d.Message != "" {
			details = append(details, d.Message)
		}
	}
	if len(details) == 0 {
		return errResp.Error.Message
	}
	return errResp.Error.Message + " (details: " + strings.Join(details, "; ") + ")"
}

// withTraceID 在错误信息后附带服务端返回的 trace id，便于在 APM / 日志系统中定位问题
func withTraceID(msg, traceID string) string {
	if traceID == "" {
		return msg
	}
	return fmt.Sprintf("%s (trace_id: %s)", msg, traceID)
}

// buildWebSocketURL 构造 ws(s):// 地址
func (c *SvcBasedClient) buildWebSocketURL(path string, query url.Values) (string, error) {
	baseURL := c.cli.BaseURL
	if baseURL == "" {
		return "", errors.New("bkms base url is empty")
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return "", errors.Wrap(err, "parse bkms base url")
	}

	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
	default:
		return "", errors.Errorf("unsupported bkms base url scheme %q", u.Scheme)
	}

	basePath := strings.TrimRight(u.EscapedPath(), "/")
	escapedPath := basePath + path
	unescaped, err := url.PathUnescape(escapedPath)
	if err != nil {
		return "", errors.Wrap(err, "build websocket path")
	}
	u.Path = unescaped
	u.RawPath = escapedPath

	if query != nil {
		u.RawQuery = query.Encode()
	}
	return u.String(), nil
}

// keepAlive 定期向 Server 发送 ping，检测 CLI↔Server 连接存活。 ping 超时则主动关闭连接。
func (c *portForwardNetConn) keepAlive(ctx context.Context) {
	ticker := time.NewTicker(portForwardPingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			pingCtx, pingCancel := context.WithTimeout(ctx, portForwardPingTimeout)
			err := c.wsConn.Ping(pingCtx)
			pingCancel()
			if err != nil {
				_ = c.Close()
				return
			}
		case <-c.done:
			return
		case <-ctx.Done():
			return
		}
	}
}

func (c *portForwardNetConn) Close() error {
	c.closeOnce.Do(func() {
		c.cancel()
		close(c.done)
		c.closeErr = c.Conn.Close()
	})
	return c.closeErr
}

// portForwardConnectPath 构建 port-forward 连接路径和查询参数。
func portForwardConnectPath(appID, envName, instanceID string, remotePort, localPort int) (string, url.Values) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/envs/%s/instances/%s/port-forward/connect",
		url.PathEscape(appID), url.PathEscape(envName), url.PathEscape(instanceID))
	query := url.Values{}
	query.Set("remotePort", strconv.Itoa(remotePort))
	query.Set("localPort", strconv.Itoa(localPort))
	return path, query
}
