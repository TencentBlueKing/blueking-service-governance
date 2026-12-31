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

package helm

import (
	"context"
	"net"
	"strings"

	"github.com/hashicorp/go-multierror"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
)

// DeployStage 标识失败发生在哪一步，区分 Chart 校验、Values 处理和 Helm 执行
type DeployStage int

const (
	StageChartLint DeployStage = iota + 1
	StageValues
	StageRelease
)

// DeployError 保留当前步骤的完整错误，外层的应用和版本信息只用于排查
type DeployError struct {
	Stage DeployStage
	Err   error
}

var _ error = (*DeployError)(nil)

// newChartLintError 合并校验原因，Chart 名称和版本留在外层错误上下文中
func newChartLintError(chartName, chartVersion string, lintErrs []string) error {
	err := &DeployError{Stage: StageChartLint, Err: errors.New(strings.Join(lintErrs, "; "))}
	return errors.Wrapf(err, "lint chart %s version %s", chartName, chartVersion)
}

// newInvalidValuesError 标记用户的 Values 模板或 YAML 解析失败
func newInvalidValuesError(err error) *DeployError {
	return &DeployError{Stage: StageValues, Err: err}
}

// newReleaseError 标记 Helm SDK 在预览、部署或回滚时返回的错误
func newReleaseError(err error) *DeployError {
	return &DeployError{Stage: StageRelease, Err: err}
}

// Error 保留 Helm 批量创建资源时汇总的所有失败原因
func (e *DeployError) Error() string {
	return e.Err.Error()
}

// Unwrap 允许上层匹配原始的 Kubernetes 错误
func (e *DeployError) Unwrap() error {
	return e.Err
}

// IsInfraFailure 判断发布是否遇到网络或集群服务故障，资源耗尽由部署入口优先处理
func (e *DeployError) IsInfraFailure() bool {
	// Helm Install 可能一次返回多个 StatusError，单次 errors.As 只会命中第一个
	var batch *multierror.Error
	if errors.As(e.Err, &batch) {
		return lo.SomeBy(batch.Errors, isClusterInfraErr)
	}

	return isClusterInfraErr(e.Err)
}

// isClusterInfraErr 只按错误类型识别基础设施故障，不按业务资源名或 URL 猜测
func isClusterInfraErr(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}

	return k8serrors.IsUnauthorized(err) || k8serrors.IsServiceUnavailable(err) ||
		k8serrors.IsTimeout(err) || k8serrors.IsServerTimeout(err) ||
		k8serrors.IsTooManyRequests(err) || k8serrors.IsInternalError(err)
}
