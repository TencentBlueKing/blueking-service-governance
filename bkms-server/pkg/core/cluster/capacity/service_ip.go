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

package capacity

import (
	"context"
	"fmt"
	"math"
	"net"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

// CalcMaxServiceIPs 优先使用项目集群列表中的 MaxServiceNum，无法确定上限时返回 0。
// 校验集群归属时已取得网络配置，但 BCS 项目集群列表不补算上限。为避免逐集群查询详情，
// 缺少 MaxServiceNum 时，本地采用与 BCS 集群详情接口相同的 CIDR 换算逻辑：
// 根据 ServiceIPv4CIDR 计算 IPv4 地址总数 2^(32-前缀长度)。参见 BCS v1.31.0-alpha.133：
// https://github.com/TencentBlueKing/bk-bcs/blob/v1.31.0-alpha.133/bcs-services/bcs-cluster-manager/internal/actions/cluster/get.go#L67-L71
// https://github.com/TencentBlueKing/bk-bcs/blob/v1.31.0-alpha.133/bcs-services/bcs-cluster-manager/internal/utils/cidr.go#L155-L158
func CalcMaxServiceIPs(netSettings bcs.ClusterNetworkSettings) float64 {
	// 与 BCS 详情接口不同，这里不使用 CIDR 覆盖已有配置。虚拟集群的配置值不一定是实际生效的配额。
	if netSettings.MaxServiceNum > 0 {
		return float64(netSettings.MaxServiceNum)
	}
	_, ipNet, err := net.ParseCIDR(netSettings.ServiceIPv4CIDR)
	if err != nil {
		return 0
	}
	ones, bits := ipNet.Mask.Size()
	// 仅接受 IPv4 网段；/0 不作为有效的 Service 地址池配置。
	if bits != 32 || ones == 0 {
		return 0
	}
	// 与 BCS 一样统计整个网段的地址数，不扣减网络地址和广播地址。
	return math.Exp2(float64(bits - ones))
}

// fetchServiceIPUsage 查询已分配 ClusterIP 的 Service 数量。
func fetchServiceIPUsage(ctx context.Context, client bcs.Client, meta ClusterMeta) (float64, error) {
	// 排除无 IP 的 ExternalName 和 ClusterIP 为 None 的 Headless Service。
	query := fmt.Sprintf(
		`count(kube_service_info{cluster_id=%q, provider="BK_MONITOR", cluster_ip!="", cluster_ip!="None"})`,
		meta.ClusterID,
	)
	samples, err := client.MonitorQuery(ctx, meta.ProjectCode, query)
	if err != nil {
		return 0, errors.Wrap(err, "query Service IP count")
	}

	// 无分组的 count 最多返回一个样本。空向量按 0 处理，无法区分没有匹配项和监控未采集。
	switch len(samples) {
	case 0:
		logging.Debugf(ctx, "empty Service IP count for project %s, cluster %s", meta.ProjectCode, meta.ClusterID)
		return 0, nil
	case 1:
		return math.Round(samples[0].Value), nil
	default:
		return 0, errors.Errorf("expected a single Service IP count, got %d samples", len(samples))
	}
}
