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

package deploy

import (
	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/deploy"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
)

const (
	// updateDeployLong help text
	updateDeployLong = `Update an existing deployment for an application.

The --env flag supports multiple environment names separated by commas (e.g. --env prod,staging).
When multiple environments are specified, the update will be executed for each environment
sequentially. Environment names are validated against the application's available environments,
including its feature environments, before updating.

Batch release mode supports exactly one environment: --env-type and comma-separated --env
values are rejected before anything is submitted.

The --env-type flag updates every environment of the given type(s), separated by commas
(e.g. --env-type test,development). Valid types: development | test | staging | production.
--env and --env-type are mutually exclusive; exactly one of them must be provided.

If you have set a default workspace using 'workspace set', the --workspace flag
is optional. Otherwise, you must specify it explicitly.

Supported application types: trpc, taf.

This command supports four update modes, specified via the 'updateMode' field in the YAML spec file:

  [Full] - Full update with image and configuration
    imageTag:      Image tag (required)
    batchRelease:  Optional batch release block. When present, starts a batch release
                   with image + configuration; strategy accepts a strategy ID or name:
                     batchRelease:
                       strategy: <strategy ID or name>
    Rebuilds Workload and Pod.

  [Config] - Configuration only update
    batchRelease:  Optional batch release block. When present, starts a batch release
                   with configuration only (the current image tag is reused):
                     batchRelease:
                       strategy: <strategy ID or name>
    imageTag is ignored in this mode.
    Rebuilds Workload and Pod.

  [Image] - Image only update with strategy
    imageTag:      Image tag (required)
    strategy:  Update strategy (required): InplaceUpdate or RollingUpdate
    - InplaceUpdate: In-place update, restarts Pod (recommended)
    - RollingUpdate: Rolling update, rebuilds Pod

  [Grayscale] - Grayscale/Canary update for specific instances
    imageTag:      Image tag (required)
    instanceIDs: Pod names separated by semicolon (required)
    Uses InplaceUpdate strategy by default.

Adding a 'batchRelease' block to Full or Config starts a batch release:
  - Full + batchRelease:   image + configuration
  - Config + batchRelease: configuration only (current image tag is reused)

Batch release supports exactly one environment, cannot change the instance count, and
rejects 'replicas', 'strategy' and 'instanceIDs'. The CLI resolves a strategy name to its
ID before submitting, returns immediately after submission, and progress is queried with:
  bkms-cli app deploy release status --app <app> --env <env>
`
	// updateDeployExample help text
	updateDeployExample = `  # 1. Full update (update-full.yaml):
  updateMode: Full
  imageTag: v1.0.0

  # Execute full update
  bkms-cli app deploy update --app my-app --env prod -f update-full.yaml

  # 2. Config update (update-config.yaml):
  updateMode: Config

  # Execute config update
  bkms-cli app deploy update --app my-app --env prod -f update-config.yaml

  # 3. Image update (update-image.yaml):
  updateMode: Image
  imageTag: v1.0.0
  strategy: InplaceUpdate

  # Execute image update
  bkms-cli app deploy update --app my-app --env prod -f update-image.yaml

  # 4. Grayscale update (update-grayscale.yaml):
  updateMode: Grayscale
  imageTag: v1.0.0
  instanceIDs: "pod-1;pod-2"
  # Or use array format:
  # instanceIDs:
  #   - pod-1
  #   - pod-2
  #   - pod-3

  # Execute grayscale update
  bkms-cli app deploy update --app my-app --env prod -f update-grayscale.yaml

  # 5. Batch release: image + configuration (updateMode Full + batchRelease):
  updateMode: Full
  imageTag: v1.0.0
  batchRelease:
    strategy: strategy-1   # release strategy ID or name
  # Single environment only; replicas cannot be changed.

  bkms-cli app deploy update --app my-app --env prod -f update-batch-release.yaml

  # 6. Batch release: configuration only (updateMode Config + batchRelease):
  updateMode: Config
  batchRelease:
    strategy: strategy-1
  # imageTag is ignored; the current deployment's image tag is reused.

  bkms-cli app deploy update --app my-app --env prod -f update-batch-release-config.yaml

  # Query batch release progress
  bkms-cli app deploy release status --app my-app --env prod

  # Specify workspace explicitly
  bkms-cli app deploy update --workspace ws-demo --app my-app --env prod -f update-full.yaml

  # 7. Update multiple environments at once
  bkms-cli app deploy update --app my-app --env prod,staging,test -f update-image.yaml

  # 8. Update all environments of given types at once
  bkms-cli app deploy update --app my-app --env-type test,development -f update-image.yaml
`
)

// NewUpdateCmd returns a Command instance for 'app deploy update' sub command
// 更新模式：
// Full update：全量更新；更新内容：镜像Tag+配置；该更新模式会重建Workload、Pod。可带 batchRelease 块走分批发布（镜像+配置）。
// Config update：全量更新；更新内容：仅配置；该更新模式会重建Workload、Pod。可带 batchRelease 块走分批发布（仅配置，复用当前镜像）。
// Image update： 全量更新；更新内容：仅镜像Tag + 更新策略，策略：RollingUpdate（滚动更新，重建 Pod）、InplaceUpdate（原地更新，重启 Pod）
// Grayscale update： 灰度更新，更新内容：镜像Tag + 实例名称，默认为 InplaceUpdate（原地更新，重启 Pod）
func NewUpdateCmd() *cobra.Command {
	var appID, envName, envType, updateSpecFile, workspaceID string

	cmd := &cobra.Command{
		Use:     "update",
		Short:   "Update an existing application deployment",
		Long:    updateDeployLong,
		Example: updateDeployExample,
		PreRunE: cmdutil.ResolveAppPreRunE,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := deploy.UpdateDeploy(
				cmd.Context(), cmdutil.GetWorkspaceID(workspaceID), appID, envName, envType, updateSpecFile,
			); err != nil {
				return errors.Wrap(err, "update app deploy")
			}
			return nil
		},
	}

	cmdutil.AddWorkspaceFlag(cmd, &workspaceID)
	cmd.Flags().StringVar(&appID, "app", "", "application ID or name")
	cmd.Flags().StringVar(&envName, "env", "", "environment name (batch release supports exactly one)")
	cmd.Flags().
		StringVar(&envType, "env-type", "", "environment type (comma-separated): development | test | staging | production")
	cmd.Flags().StringVarP(&updateSpecFile, "update-spec-file", "f", "", "update spec file path")

	_ = cmd.MarkFlagRequired("app")
	// --env 与 --env-type 二选一，在发起请求前校验
	cmd.MarkFlagsOneRequired("env", "env-type")
	cmd.MarkFlagsMutuallyExclusive("env", "env-type")
	_ = cmd.MarkFlagRequired("update-spec-file")

	return cmd
}
