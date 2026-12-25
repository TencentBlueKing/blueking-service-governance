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

// Package app provide app command
package app

import (
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/appcfgfile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/appspec"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/build"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/component"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/dashboard"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/deploy"
	appenv "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/env"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/gpa"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/instance"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/publish"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/rainbow"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/rollout"
	appupdate "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/app/update"
)

// NewCmd create env command
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "Manage applications",
		Long: `Manage BKMS applications within workspaces.

Use this command to list and manage applications in your BKMS workspaces.`,
		DisableFlagsInUseLine: true,
	}

	// 创建应用
	cmd.AddCommand(NewCreateCmd())
	// 查看应用详情
	cmd.AddCommand(NewGetCmd())
	// 删除应用
	cmd.AddCommand(NewDeleteCmd())
	// 更新应用配置（命令组）
	cmd.AddCommand(appupdate.NewCmd())
	// 工作空间下的应用列表
	cmd.AddCommand(NewListCmd())
	// 应用构建管理（命令组）
	cmd.AddCommand(build.NewCmd())
	// 应用特性环境管理（命令组）
	cmd.AddCommand(appenv.NewCmd())
	// 应用部署管理（命令组）
	cmd.AddCommand(deploy.NewCmd())
	// 分批（灰度）发布的查询与控制（命令组）
	cmd.AddCommand(rollout.NewCmd())
	// 应用镜像管理（命令组）
	cmd.AddCommand(image.NewCmd())
	// 应用配置文件管理（命令组）
	cmd.AddCommand(appcfgfile.NewCmd())
	// 应用实例管理（命令组）
	cmd.AddCommand(instance.NewCmd())
	// 发布文件到开发模式pod中
	cmd.AddCommand(publish.NewCmd())
	// 应用部署配置管理（命令组）
	cmd.AddCommand(appspec.NewCmd())
	// 应用组件实例管理（命令组）
	cmd.AddCommand(component.NewCmd())
	// 应用仪表盘绑定管理（命令组）
	cmd.AddCommand(dashboard.NewCmd())
	// 北极星配置管理（命令组）
	cmd.AddCommand(polaris.NewCmd())
	// 七彩石入口管理（命令组）
	cmd.AddCommand(rainbow.NewCmd())
	// 自动扩缩容（GPA）配置管理（命令组）
	cmd.AddCommand(gpa.NewCmd())

	return cmd
}
