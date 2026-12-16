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

package statechange

import (
	"context"
	"net"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	bcsapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

// bcsProject 容器服务项目。容器服务没有停用项目的能力，项目始终处于启用中
type bcsProject struct {
	code string
}

func newBcsProject(_ context.Context, sys workspace.BkSystems) (platformResource, bool) {
	return bcsProject{code: sys.BkBCSProjectCode}, sys.BkBCSProjectCode != ""
}

func (p bcsProject) system() BkSystem { return BkSystemBCS }

func (p bcsProject) id() string { return p.code }

func (p bcsProject) blockedReason() LinkedSystemResBlockedReason { return LinkedSystemResUnsupported }

func (p bcsProject) get(ctx context.Context) (platformResourceInfo, error) {
	client, err := bcsapi.New(auth.MustGetUser(ctx))
	if err != nil {
		return platformResourceInfo{}, errors.Wrap(err, "create bcs client")
	}
	proj, err := client.GetProject(ctx, p.code)
	if err != nil {
		return platformResourceInfo{}, errors.Wrapf(err, "get bcs project %s", p.code)
	}
	return platformResourceInfo{name: proj.Name, enabled: lo.ToPtr(true)}, nil
}

func (p bcsProject) updateEnabledState(context.Context, bool) error {
	return errors.Wrapf(ErrLinkedSystemResNotOperable, "bcs project %s", p.code)
}

func (p bcsProject) classifyError(err error) platformFailure {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) {
		return platformFailure{reason: LinkedSystemResFailureUnavailable, detail: err.Error()}
	}
	return platformFailure{reason: LinkedSystemResFailureUnknown, detail: err.Error()}
}
