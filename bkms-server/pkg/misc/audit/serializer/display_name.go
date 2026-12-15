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

package serializer

import (
	"context"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
)

var operationTypeDisplayNames = map[audit.OperationType]i18n.Msg{
	audit.OperationTypeCreate:     i18n.Msg("Create"),
	audit.OperationTypeUpdate:     i18n.Msg("Update"),
	audit.OperationTypeRollback:   i18n.Msg("Rollback"),
	audit.OperationTypeDelete:     i18n.Msg("Delete"),
	audit.OperationTypeBuild:      i18n.Msg("Build"),
	audit.OperationTypeDeploy:     i18n.Msg("Deploy"),
	audit.OperationTypeUninstall:  i18n.Msg("Uninstall"),
	audit.OperationTypeScale:      i18n.Msg("Scale"),
	audit.OperationTypeGray:       i18n.Msg("Gray Release"),
	audit.OperationTypeExecute:    i18n.Msg("Execute"),
	audit.OperationTypePublish:    i18n.Msg("Hot Update"),
	audit.OperationTypeRestart:    i18n.Msg("Process Restart"),
	audit.OperationTypeContinue:   i18n.Msg("Continue Release"),
	audit.OperationTypePause:      i18n.Msg("Pause"),
	audit.OperationTypeBackward:   i18n.Msg("Rollback Previous Batch"),
	audit.OperationTypeSkip:       i18n.Msg("Skip Remaining Batches"),
	audit.OperationTypeViewSecret: i18n.Msg("View Sensitive Information"),
}

var resourceTypeDisplayNames = map[audit.ResourceType]i18n.Msg{
	audit.ResourceTypeWorkspace:               i18n.Msg("Workspace"),
	audit.ResourceTypeEnv:                     i18n.Msg("Environment"),
	audit.ResourceTypeApp:                     i18n.Msg("Application"),
	audit.ResourceTypeInstance:                i18n.Msg("Application Instance"),
	audit.ResourceTypeComponentDef:            i18n.Msg("Component Definition"),
	audit.ResourceTypeClusterAddon:            i18n.Msg("Cluster Addon"),
	audit.ResourceTypePortPool:                i18n.Msg("Port Pool"),
	audit.ResourceTypeAlertStrategy:           i18n.Msg("Alert Strategy"),
	audit.ResourceTypeDashboard:               i18n.Msg("Dashboard"),
	audit.ResourceTypeFrameworkConfigTemplate: i18n.Msg("Framework Config Template"),
	audit.ResourceTypeBuildNode:               i18n.Msg("Build Node"),
}

var attributeDisplayNames = map[audit.Attribute]i18n.Msg{
	audit.AttributeDisplayName:              i18n.Msg("Display Name"),
	audit.AttributeHelmSpec:                 i18n.Msg("Helm Configuration"),
	audit.AttributeAppModel:                 i18n.Msg("Application Model"),
	audit.AttributeAppConfigFile:            i18n.Msg("Configuration File"),
	audit.AttributeBuildConfig:              i18n.Msg("Build Configuration"),
	audit.AttributeBuildSource:              i18n.Msg("Build Source"),
	audit.AttributeUserRole:                 i18n.Msg("Workspace Role"),
	audit.AttributeAppComponents:            i18n.Msg("Application Components"),
	audit.AttributeWorkspaceComponent:       i18n.Msg("Workspace Component"),
	audit.AttributeWorkspaceAppSpecDefaults: i18n.Msg("Application Default Configuration"),
	audit.AttributeReleaseStrategy:          i18n.Msg("Release Strategy"),
	audit.AttributeReplicas:                 i18n.Msg("Replicas"),
	audit.AttributeInstance:                 i18n.Msg("Application Instance"),
	audit.AttributeWebConsole:               "WebConsole",
	audit.AttributeWeTerm:                   "WeTerm",
	audit.AttributePortForward:              i18n.Msg("Port Forward"),
	audit.AttributeAdminCommand:             i18n.Msg("Admin Command"),
	audit.AttributeEnvVars:                  i18n.Msg("Environment Variables"),
	audit.AttributeHelmChart:                "Helm Chart",
	audit.AttributeScopedEnvVars:            i18n.Msg("Scoped Environment Variables"),
	audit.AttributePolaris:                  i18n.Msg("Polaris"),
	audit.AttributeGPA:                      i18n.Msg("Auto Scaling Configuration"),
	audit.AttributeHostPort:                 i18n.Msg("HostPort Mapping"),
	audit.AttributeVisibleEnvNames:          i18n.Msg("Visible Environments"),
	audit.AttributeImageRegistry:            i18n.Msg("Image Registry"),
	audit.AttributeBatchRelease:             i18n.Msg("Batch Release"),
	audit.AttributePolarisAccessPoint:       i18n.Msg("Polaris Access Point"),
	audit.AttributeClusterToken:             i18n.Msg("Cluster Token"),
	audit.AttributeWorkspaceCluster:         i18n.Msg("Workspace Cluster"),
}

var resultDisplayNames = map[audit.Result]i18n.Msg{
	audit.ResultSuccess: i18n.Msg("Success"),
	audit.ResultFailed:  i18n.Msg("Failed"),
}

// OperationTypeDisplayName 返回操作类型按 ctx 语言的展示名称，未知类型返回原始值
func OperationTypeDisplayName(ctx context.Context, t audit.OperationType) string {
	return displayName(ctx, operationTypeDisplayNames, t)
}

// ResourceTypeDisplayName 返回资源类型按 ctx 语言的展示名称，未知类型返回原始值
func ResourceTypeDisplayName(ctx context.Context, t audit.ResourceType) string {
	return displayName(ctx, resourceTypeDisplayNames, t)
}

// AttributeDisplayName 返回资源属性按 ctx 语言的展示名称，未知属性返回原始值
func AttributeDisplayName(ctx context.Context, a audit.Attribute) string {
	return displayName(ctx, attributeDisplayNames, a)
}

// ResultDisplayName 返回操作结果按 ctx 语言的展示名称，未知结果返回原始值
func ResultDisplayName(ctx context.Context, r audit.Result) string {
	return displayName(ctx, resultDisplayNames, r)
}

func displayName[T ~string](ctx context.Context, names map[T]i18n.Msg, v T) string {
	if msg, ok := names[v]; ok {
		return i18n.T(ctx, msg)
	}
	return string(v)
}
