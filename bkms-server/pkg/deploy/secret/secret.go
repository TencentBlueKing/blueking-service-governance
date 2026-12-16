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

// Package secret manages image pull secrets used when deploying applications.
package secret

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"

	"github.com/distribution/reference"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/credentials"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/gvr"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/registry"
)

// ImagePullSecretSyncer 是镜像仓库拉取凭证的 Secret 同步器，用于管理集群内的 ImagePullSecret 资源
type ImagePullSecretSyncer struct {
	db          *mongo.Database
	workspaceID string
	clusterID   string
	namespace   string
	appID       string
	buildCfg    *build.AppBuildConfig

	workspaceRepo    string
	workspacePullKey string
}

// GeneratePullKey 部署记录独立使用带字段边界的指纹，不改变历史快照和晋级记录的仓库键
func GeneratePullKey(repo, username, password string) string {
	data := fmt.Sprintf("%q:%q:%q", repo, username, password)
	return fmt.Sprintf("v1:%x", sha256.Sum256([]byte(data)))
}

// ExpectWorkspaceImage 使用空间仓库部署时，下发前核对本次解析的镜像及凭证
func (m *ImagePullSecretSyncer) ExpectWorkspaceImage(repo, pullKey string) {
	m.workspaceRepo, m.workspacePullKey = repo, pullKey
}

// NewImagePullSecretSyncer 创建 ImagePullSecretSyncer 实例
func NewImagePullSecretSyncer(
	db *mongo.Database,
	env *bkmsenv.Environment,
	appID string,
	buildCfg *build.AppBuildConfig,
) *ImagePullSecretSyncer {
	return &ImagePullSecretSyncer{
		db:          db,
		workspaceID: env.WorkspaceID,
		clusterID:   env.Cluster.ClusterID,
		namespace:   env.Cluster.Namespace,
		appID:       appID,
		buildCfg:    buildCfg,
	}
}

// genImagePullSecretName 生成 bkms 下发的镜像仓库的 imagePullSecret 名称（工作空间级）
func genImagePullSecretName(workspaceID string) string {
	return fmt.Sprintf("bkms-image-pull-secret-%s", workspaceID)
}

// genAppImagePullSecretName 生成应用级的 imagePullSecret 名称
func genAppImagePullSecretName(workspaceID, appID string) string {
	return fmt.Sprintf("%s-%s", genImagePullSecretName(workspaceID), appID)
}

// hasCustomImageCredential 判断构建配置中是否包含应用自定义镜像凭证
func hasCustomImageCredential(buildCfg *build.AppBuildConfig) bool {
	if buildCfg == nil || buildCfg.Image == nil {
		return false
	}
	// 必须是用户名 & 密码都是有效值才会使用应用级的 ImagePullSecret
	return credentials.HasUserPass(buildCfg.Image.Username, buildCfg.Image.Password)
}

// ResolveImagePullSecretName 根据构建配置解析部署时应该引用的 imagePullSecret 名称
func ResolveImagePullSecretName(workspaceID, appID string, buildCfg *build.AppBuildConfig) string {
	if appID != "" && hasCustomImageCredential(buildCfg) {
		return genAppImagePullSecretName(workspaceID, appID)
	}
	return genImagePullSecretName(workspaceID)
}

// Sync 确保集群中经存在镜像拉取的 Secret，且其 Auth 信息需与数据库中保持一致
func (m *ImagePullSecretSyncer) Sync(ctx context.Context) error {
	// 1. 先确保对应的命名空间已经存在，如果不存在则需要报错
	if err := m.validateNamespace(ctx); err != nil {
		return err
	}

	clusterCfg, err := cluster.NewConfigForWorkspace(ctx, m.workspaceID, m.clusterID)
	if err != nil {
		return errors.Wrap(err, "build cluster config")
	}
	client := k8sclient.NewWithGVR(clusterCfg, gvr.Secret)

	// 2. 获取镜像仓库凭证信息
	auths, err := m.genAuthsData(ctx)
	if err != nil {
		return errors.Wrapf(err, "get workspace %s image registry auths", m.workspaceID)
	}

	// 3. 生成镜像拉取 Secret 的 manifest
	manifest, err := m.genSecretManifest(auths)
	if err != nil {
		return errors.Wrapf(err, "generate workspace %s image pull secret manifest", m.workspaceID)
	}

	// 4. 下发 image-pull-secret 到集群内（更新 / 创建）
	if _, err = client.Upsert(ctx, m.namespace, manifest, metav1.PatchOptions{}); err != nil {
		return errors.Wrapf(err, "upsert workspace %s image pull secret", m.workspaceID)
	}
	return nil
}

// validateNamespace 检查命名空间是否已经存在
func (m *ImagePullSecretSyncer) validateNamespace(ctx context.Context) error {
	clusterCfg, err := cluster.NewConfigForWorkspace(ctx, m.workspaceID, m.clusterID)
	if err != nil {
		return errors.Wrap(err, "build cluster config")
	}
	client := k8sclient.NewWithGVR(clusterCfg, gvr.NS)
	// 检查 k8s 命名空间是否存在
	if _, err = client.Get(ctx, "", m.namespace, metav1.GetOptions{}); err != nil {
		return errors.Wrapf(err, "get namespace: %s", m.namespace)
	}
	return nil
}

// genAuthsData 生成镜像仓库的凭证信息
func (m *ImagePullSecretSyncer) genAuthsData(ctx context.Context) (map[string]any, error) {
	imageRegistries, err := store.Of(m.db, registry.ImageRegistryMeta).List(ctx, registry.ByWorkspace(m.workspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "list image registry for workspace: %s", m.workspaceID)
	}

	return m.buildAuths(imageRegistries)
}

// buildAuths 空间 Secret 由多个应用共用，凭证已轮换时终止部署，不用旧值覆盖新值
func (m *ImagePullSecretSyncer) buildAuths(imageRegistries []registry.ImageRegistry) (map[string]any, error) {
	matched := m.workspacePullKey == ""
	auths := map[string]any{}
	// 空间镜像路径为 <registry>/<应用名>，只核对目标仓库最终写入 Secret 的凭证
	for _, reg := range imageRegistries {
		if m.workspaceRepo != "" && reg.Registry == path.Dir(m.workspaceRepo) {
			matched = GeneratePullKey(m.workspaceRepo, reg.Username, reg.Password) == m.workspacePullKey
		}

		auths[reg.Registry] = map[string]any{
			"username": reg.Username,
			"password": reg.Password,
		}
	}

	if !matched {
		return nil, errors.Errorf("workspace %s image registry changed during deployment", m.workspaceID)
	}

	addImageConfigAuth(auths, m.buildCfg)
	return auths, nil
}

func addImageConfigAuth(auths map[string]any, buildCfg *build.AppBuildConfig) {
	if !hasCustomImageCredential(buildCfg) {
		return
	}

	// 与 kubelet 一样补全 Docker Hub 短名，仍按仓库路径匹配；无法解析的存量配置沿用原值
	name := buildCfg.Image.Name
	if named, err := reference.ParseNormalizedNamed(name); err == nil {
		name = named.Name()
	}

	auths[name] = map[string]any{
		"username": buildCfg.Image.Username,
		"password": buildCfg.Image.Password,
	}
}

// genSecretManifest 生成镜像拉取 Secret 的 manifest
func (m *ImagePullSecretSyncer) genSecretManifest(auths map[string]any) (map[string]any, error) {
	// 按指定格式生成 docker config json
	dockerCfgJson, err := json.Marshal(map[string]any{"auths": auths})
	if err != nil {
		return nil, errors.Wrapf(err, "marshal docker config json")
	}

	// 组装 secret manifest
	return map[string]any{
		"apiVersion": "v1",
		"kind":       k8skind.Secret,
		"metadata": map[string]any{
			"name": ResolveImagePullSecretName(m.workspaceID, m.appID, m.buildCfg),
		},
		"type": string(v1.SecretTypeDockerConfigJson),
		"data": map[string]any{
			// 需要将 docker config json 进行 base64 编码
			v1.DockerConfigJsonKey: base64.StdEncoding.EncodeToString(dockerCfgJson),
		},
	}, nil
}
