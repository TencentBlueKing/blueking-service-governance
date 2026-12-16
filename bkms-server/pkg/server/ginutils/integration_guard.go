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

package ginutils

import (
	"github.com/gin-gonic/gin"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bscp"
	bscpapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bscp/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/kubeinsight"
)

// RequireBSCP 当前环境关闭了 BSCP 对接时，拦截 BSCP 相关接口并返回明确的未启用错误
func RequireBSCP() gin.HandlerFunc {
	return func(c *gin.Context) {
		if bscp.IsDisabled() {
			bkerrs.AbortWithErr(c, bscpapierrs.WrapDisabled(bscp.ErrDisabled))
			return
		}
		c.Next()
	}
}

// RequireKubeInsight 当前环境关闭了 KubeInsight（集群诊断）对接时，拦截集群诊断相关接口并返回明确的未启用错误
func RequireKubeInsight() gin.HandlerFunc {
	return func(c *gin.Context) {
		if kubeinsight.IsDisabled() {
			bkerrs.AbortWithErr(c, bkerrs.NewKubeInsightDisabled())
			return
		}
		c.Next()
	}
}

// RequireLinkedSystemResStateChange 当前环境关闭了工作空间关联资源启停时，拦截关联资源接口并返回明确的未启用错误。
func RequireLinkedSystemResStateChange() gin.HandlerFunc {
	return func(c *gin.Context) {
		if config.G == nil || !config.G.FeatureIntegrations.EnableLinkedSystemResStateChange {
			bkerrs.AbortWithErr(c, bkerrs.NewLinkedSystemResStateChangeDisabled())
			return
		}
		c.Next()
	}
}
