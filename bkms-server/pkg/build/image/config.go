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

package build

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/credentials"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
)

// SourceType 应用来源
type SourceType string

const (
	// SourceTypeCodeRepository 由代码仓库构建的镜像
	SourceTypeCodeRepository SourceType = "codeRepository"
	// SourceTypeImageRegistry 直接使用指定仓库的镜像，无需执行构建
	SourceTypeImageRegistry SourceType = "imageRegistry"
	// SourceTypePipeline 由流水线构建的镜像, 仅 trpc 应用使用
	SourceTypePipeline SourceType = "pipeline"
)

// VersionType 推荐版本号类型
type VersionType string

const (
	// VersionTypeSemver 语义化版本（如 v1.0.1）
	VersionTypeSemver VersionType = "semver"
	// VersionTypeCustom 自定义版本（分支/Tag + 构建时间）
	VersionTypeCustom VersionType = "custom"
)

// MaxCustomTagPrefixLength 自定义 Tag 前缀最大长度
const MaxCustomTagPrefixLength = 16

// 平台通用构建配置校验阈值。
const (
	// MaxPlatformBuildCommandCount 命令列表允许的最大条数。
	MaxPlatformBuildCommandCount = 32
	// MaxPlatformBuildCommandLen 单条命令允许的最大长度。
	MaxPlatformBuildCommandLen = 4096
	// MaxPlatformBuildExtraFileCount 打包额外文件路径允许的最大条数
	MaxPlatformBuildExtraFileCount = 32
	// MaxPlatformBuildExtraFileLen 单条打包额外文件路径允许的最大长度
	MaxPlatformBuildExtraFileLen = 256
)

// CustomTagOpts 自定义 Tag 选项，仅当 TagConfig.Type 为 custom 时有效
// 不单独落库：作为 build_configs 文档中 tagConfig.customOpts 的子文档存储
type CustomTagOpts struct {
	// Prefix 自定义前缀（可选，最长 MaxCustomTagPrefixLength 个字符）
	Prefix string `bson:"prefix" json:"prefix"`
	// WithRevision 是否包含分支/Tag 名称
	WithRevision bool `bson:"withRevision" json:"withRevision"`
	// WithBuildTime 是否包含构建时间戳
	WithBuildTime bool `bson:"withBuildTime" json:"withBuildTime"`
}

// TagConfig 镜像 Tag 配置
// 不单独落库：作为 build_configs 文档中 tagConfig 的子文档存储
type TagConfig struct {
	// Type 版本号类型: semver / custom / 空字符串
	Type VersionType `bson:"type" json:"type"`
	// CustomOpts 自定义 Tag 选项，仅当 Type 为 custom 时有效
	CustomOpts *CustomTagOpts `bson:"customOpts,omitempty" json:"customOpts,omitempty"`
}

// IsAutoGenerateEnabled 是否已配置自动生成镜像 Tag（semver / custom）。
// Type 为空表示未开启推荐版本号，自动触发构建前须拒绝
func (c TagConfig) IsAutoGenerateEnabled() bool {
	return c.Type == VersionTypeSemver || c.Type == VersionTypeCustom
}

// RepositoryType 代码源名称
type RepositoryType string

// RepositoryTypeTGit 历史取值，即 bkci_git 代码源 TGit
const RepositoryTypeTGit RepositoryType = config.LegacySourceProviderName

// ImageBuildMode 镜像构建方式。
type ImageBuildMode string

const (
	// ImageBuildModeRepositoryDockerfile 使用代码仓库中的 Dockerfile 构建镜像。
	ImageBuildModeRepositoryDockerfile ImageBuildMode = "repositoryDockerfile"
	// ImageBuildModePlatform 使用平台通用构建配置构建镜像。
	ImageBuildModePlatform ImageBuildMode = "platform"
)

// DefaultConfigName 创建/迁移时的配置名；是否默认看 DefaultConfigID，不随切换改名
const DefaultConfigName = "default"

// BuildConfig 一份构建配置（build_configs）；来源字段在 BuildSource
type BuildConfig struct {
	// ID 配置 ID
	ID bson.ObjectID `bson:"_id,omitempty"`
	// AppID 应用 ID
	AppID string `bson:"appID"`
	// TenantID 所属租户，由 store 层自动写入
	TenantID string `json:"-" bson:"tenantID"`
	// Name 配置名称（未删除间唯一；创建/迁移为 DefaultConfigName）
	Name string `bson:"name"`
	// TagConfig 镜像 Tag 配置
	TagConfig TagConfig `bson:"tagConfig,omitempty"`
	// CodeRepoBuild 代码仓库来源下本配置的构建选项
	CodeRepoBuild *CodeRepoBuildConfig `bson:"codeRepo,omitempty"`
	// Image 直接拉取成品镜像时使用的仓库与可选认证信息
	Image *ImageConfig `bson:"image,omitempty"`
	// PipelineBuild 流水线来源下本配置的构建选项, 目前仅 trpc 类型 app 支持
	PipelineBuild *PipelineBuildConfig `bson:"pipeline,omitempty"`

	// Deleted 软删除；记录只存配置 ID，删后仍可按 ID 取名称
	Deleted bool `bson:"deleted"`

	// Creator 创建人，存量迁移而来的配置为空
	Creator string `bson:"creator"`
	// Updater 最近一次修改人，存量迁移而来的配置为空
	Updater string `bson:"updater"`
	// CreatedAt 创建时间
	CreatedAt time.Time `bson:"createdAt"`
	// UpdatedAt 更新时间
	UpdatedAt time.Time `bson:"updatedAt"`
}

// BuildSource 应用构建来源（build_sources，每应用一条）；对全部配置生效
type BuildSource struct {
	// AppID 应用 ID
	AppID string `bson:"appID"`
	// TenantID 所属租户，由 store 层自动写入
	TenantID string `json:"-" bson:"tenantID"`

	// SourceType 应用来源类型
	SourceType SourceType `bson:"sourceType"`
	// CodeRepo 代码库，仅代码仓库来源有值
	CodeRepo *CodeRepo `bson:"codeRepo,omitempty"`
	// PipelineID 蓝盾流水线 ID，仅流水线来源有值
	PipelineID string `bson:"pipelineID,omitempty"`
	// DefaultConfigID 默认配置 ID（不可删；写入中途失败时可空；来源可无配置）
	DefaultConfigID *bson.ObjectID `bson:"defaultConfigID,omitempty"`

	// CreatedAt 创建时间
	CreatedAt time.Time `bson:"createdAt"`
	// UpdatedAt 更新时间
	UpdatedAt time.Time `bson:"updatedAt"`
}

// IsDefault 判断 id 是否为当前默认配置
func (s *BuildSource) IsDefault(id bson.ObjectID) bool {
	return s != nil && s.DefaultConfigID != nil && *s.DefaultConfigID == id
}

// AppBuildConfig 来源 + 一份配置的合成视图（不落库）。
// 读模型与整包写入（Create/UpdateAppBuildConfig）用本类型；
// 多配置管理的创建/更新/切换请用 BuildConfigWrite / SwitchBuildSourceWrite。
type AppBuildConfig struct {
	// AppID 应用 ID
	AppID string
	// ConfigID 配置 ID（未写入时为零值）
	ConfigID bson.ObjectID
	// ConfigName 配置名称
	ConfigName string
	// IsDefault 是否为默认配置（只读）
	IsDefault bool

	// SourceType 应用来源类型
	SourceType SourceType
	// TagConfig 镜像 Tag 配置
	TagConfig TagConfig
	// CodeRepo 代码库与构建选项，仅代码仓库来源有值
	CodeRepo *CodeRepoConfig
	// Image 直接拉取成品镜像时使用的仓库与可选认证信息
	Image *ImageConfig
	// Pipeline 流水线配置, 目前仅 trpc 类型 app 支持
	Pipeline *PipelineConfig

	// Creator / Updater 配置创建人、最近修改人（只读）
	Creator string
	Updater string
	// CreatedAt / UpdatedAt 配置创建、更新时间（只读）
	CreatedAt time.Time
	UpdatedAt time.Time
}

// BuildConfigWrite Create/UpdateBuildConfig 写入参数（只写 build_configs）。
// ConfigID 创建忽略、更新必填；SourceType 仅校验；CodeRepo/Pipeline 只落配置侧。
type BuildConfigWrite struct {
	AppID      string
	ConfigID   bson.ObjectID
	ConfigName string
	SourceType SourceType
	TagConfig  TagConfig
	CodeRepo   *CodeRepoConfig
	Image      *ImageConfig
	Pipeline   *PipelineConfig
}

// SwitchBuildSourceWrite 切换来源类型时的写入参数（新来源 + 新默认配置内容）
type SwitchBuildSourceWrite struct {
	AppID      string
	SourceType SourceType
	TagConfig  TagConfig
	CodeRepo   *CodeRepoConfig
	Image      *ImageConfig
	Pipeline   *PipelineConfig
}

// ToBuildConfigWrite 从读模型/整包视图取出多配置管理写入所需字段
func (c *AppBuildConfig) ToBuildConfigWrite() *BuildConfigWrite {
	if c == nil {
		return nil
	}
	return &BuildConfigWrite{
		AppID:      c.AppID,
		ConfigID:   c.ConfigID,
		ConfigName: c.ConfigName,
		SourceType: c.SourceType,
		TagConfig:  c.TagConfig,
		CodeRepo:   c.CodeRepo,
		Image:      c.Image,
		Pipeline:   c.Pipeline,
	}
}

// toBuildConfig 拆出写入 build_configs 的文档（不含审计字段，由调用方填写）
func (w *BuildConfigWrite) toBuildConfig() *BuildConfig {
	cfg := &BuildConfig{
		ID:        w.ConfigID,
		AppID:     w.AppID,
		Name:      w.ConfigName,
		TagConfig: w.TagConfig,
		Image:     w.Image,
	}
	if w.CodeRepo != nil {
		cfg.CodeRepoBuild = lo.ToPtr(w.CodeRepo.CodeRepoBuildConfig)
	}
	if w.Pipeline != nil {
		cfg.PipelineBuild = &PipelineBuildConfig{Params: w.Pipeline.Params}
	}
	return cfg
}

func switchBuildSourceWriteFromApp(cfg *AppBuildConfig) *SwitchBuildSourceWrite {
	return &SwitchBuildSourceWrite{
		AppID:      cfg.AppID,
		SourceType: cfg.SourceType,
		TagConfig:  cfg.TagConfig,
		CodeRepo:   cfg.CodeRepo,
		Image:      cfg.Image,
		Pipeline:   cfg.Pipeline,
	}
}

// toAppBuildConfig 转成可 split 的合成视图，仅供 switchBuildSource 内部拆源/拆配置
func (w *SwitchBuildSourceWrite) toAppBuildConfig() *AppBuildConfig {
	return &AppBuildConfig{
		AppID:      w.AppID,
		SourceType: w.SourceType,
		TagConfig:  w.TagConfig,
		CodeRepo:   w.CodeRepo,
		Image:      w.Image,
		Pipeline:   w.Pipeline,
	}
}

// PipelineType 由来源推导：代码仓库→dockerfile，流水线→pipelineID，其余为空
func (c *AppBuildConfig) PipelineType() string {
	switch c.SourceType {
	case SourceTypeCodeRepository:
		return string(bkci.PipelineTypeDockerfile)
	case SourceTypePipeline:
		if c.Pipeline != nil {
			return c.Pipeline.PipelineID
		}
	}
	return ""
}

// CodeRepoConfig 代码库（来源）+ 构建选项（配置）的合成视图
type CodeRepoConfig struct {
	CodeRepo
	CodeRepoBuildConfig
}

// CodeRepo 应用代码库（存 build_sources.codeRepo；Username/Password 不落库）
type CodeRepo struct {
	// Type 代码源名称，即配置 sourceProviders 中的 name
	Type RepositoryType `bson:"type"`
	// RepoAlias 代码库别名
	RepoAlias string `bson:"repoAlias"`
	// RepoURL 代码仓库地址
	RepoURL string `bson:"repoURL"`
	// Username 仓库账号，只随请求传递，不存储
	Username string `json:"-" bson:"-"`
	// Password 仓库密码，只随请求传递，不存储
	Password string `json:"-" bson:"-"`
}

// ToSaveSpec 将构建来源的代码库转换为工作空间代码库参数。
func (r *CodeRepo) ToSaveSpec(workspaceID string) coderepo.SaveSpec {
	return coderepo.SaveSpec{
		WorkspaceID: workspaceID,
		Provider:    string(r.Type),
		URL:         r.RepoURL,
		Alias:       r.RepoAlias,
		Username:    r.Username,
		Password:    r.Password,
	}
}

// CodeRepoBuildConfig 单份配置的代码仓库构建选项（存 build_configs.codeRepo）
type CodeRepoBuildConfig struct {
	// DefaultBranch 默认分支，指构建时不手动挑选任何分支时的默认值
	DefaultBranch string `bson:"defaultBranch"`
	// SourceDir 应用源码目录（构建目录），为空表示仓库根目录；非空时必须是仓库内相对路径
	SourceDir string `bson:"sourceDir"`
	// Dockerfile Dockerfile 文件路径，为空表示使用默认路径（根目录下的 Dockerfile）
	Dockerfile string `bson:"dockerfile"`
	// FIXME: 当前前端仍使用 dockerBuildArgs，后续需要切换为 BuildArgs
	// DockerBuildArgs Docker 构建参数
	DockerBuildArgs map[string]string `bson:"dockerBuildArgs,omitempty"`
	// ImageBuildMode 镜像构建方式；空值表示 repositoryDockerfile。
	ImageBuildMode ImageBuildMode `bson:"imageBuildMode,omitempty"`
	// PlatformBuildConfig 平台通用构建配置，仅平台通用构建方式有效。
	PlatformBuildConfig *PlatformBuildConfig `bson:"platformBuildConfig,omitempty"`
}

// EffectiveImageBuildMode 返回有效的镜像构建方式。
func (c *CodeRepoConfig) EffectiveImageBuildMode() ImageBuildMode {
	if c == nil {
		return ImageBuildModeRepositoryDockerfile
	}
	if c.ImageBuildMode != "" {
		return NormalizeImageBuildMode(c.ImageBuildMode)
	}
	if c.PlatformBuildConfig != nil {
		return ImageBuildModePlatform
	}
	return ImageBuildModeRepositoryDockerfile
}

// ValidateDockerBuildArgs 校验构建参数能按行安全传给流水线
//
// 流水线参数把 KEY=VALUE 按换行拼接，构建脚本再逐行拆回 --build-arg：键或值含换行会拆错参数，
// 还会提前闭合脚本中承接参数的 heredoc，让后续内容被当作命令执行；键为空或含 = 时无法区分键值
func (c *CodeRepoConfig) ValidateDockerBuildArgs() error {
	if c == nil {
		return nil
	}

	// 按键排序遍历，同一份配置总是报同一个错误
	for _, key := range slices.Sorted(maps.Keys(c.DockerBuildArgs)) {
		if key == "" || strings.ContainsAny(key, "=\r\n") {
			return errors.Errorf("key %q must be non-empty and must not contain '=' or line breaks", key)
		}
		if strings.ContainsAny(c.DockerBuildArgs[key], "\r\n") {
			return errors.Errorf("value of %s must not contain line breaks", key)
		}
	}
	return nil
}

// PlatformBuildConfig 平台通用构建配置。
// 不单独落库：作为 build_configs 文档中 codeRepo.platformBuildConfig 的子文档存储
type PlatformBuildConfig struct {
	// BuilderImage 构建阶段基础镜像
	BuilderImage string `bson:"builderImage"`
	// RunnerImage 运行阶段基础镜像
	RunnerImage string `bson:"runnerImage"`
	// ArtifactDir 构建产物目录，保存的是规范化后的值；为空表示未配置，由 Dockerfile 生成器按语言默认值处理
	ArtifactDir string `bson:"artifactDir,omitempty"`
	// Commands 命令配置
	Commands *BuildCommands `bson:"commands,omitempty"`
	// ExtraFiles 相对构建目录的额外文件路径。go / cpp 的 runner 阶段从构建上下文 COPY 到 /app；
	// python 单阶段模板整体拷贝源码到产物目录，不再单独拷贝这些文件
	ExtraFiles []string `bson:"extraFiles,omitempty"`
}

// BuildCommands 平台通用构建命令配置。
// 不单独落库：作为 build_configs 文档中 codeRepo.platformBuildConfig.commands 的子文档存储
type BuildCommands struct {
	// PreBuild 编译前置命令列表
	PreBuild []string `bson:"preBuild,omitempty"`
	// Build 编译命令列表
	Build []string `bson:"build,omitempty"`
	// RuntimeEnv 运行环境命令列表
	RuntimeEnv []string `bson:"runtimeEnv,omitempty"`
	// Start 启动命令
	Start string `bson:"start,omitempty"`
}

// ImageConfig 镜像配置
// 不单独落库：作为 build_configs 文档中 image 的子文档存储，密码加密存储
type ImageConfig struct {
	// Name 镜像名称（不包含镜像 Tag）
	// e.g. "myapp" or "hub.bktencent.com/blueking/myapp"
	Name string `bson:"name"`
	// 仅保存对空间凭证的引用；存量配置未指定时仍使用应用账密或匿名访问。
	UseWorkspaceCredential bool `bson:"useWorkspaceCredential,omitempty"`
	// Username 用户名
	Username string `bson:"username"`
	// Password 密码
	Password string `bson:"password" audit:"mask"`
}

// PipelineConfig 流水线 ID（来源）+ 参数（配置）的合成视图
type PipelineConfig struct {
	// PipelineID 流水线 ID
	PipelineID string `bson:"pipelineID"`
	// Params 构建流水线参数
	Params map[string]string `bson:"params,omitempty"`
}

// PipelineBuildConfig 单份配置的流水线参数（存 build_configs.pipeline）
type PipelineBuildConfig struct {
	// Params 构建流水线参数
	Params map[string]string `bson:"params,omitempty"`
}

// newAppBuildConfig 合成构建来源与其中一份构建配置
func newAppBuildConfig(src *BuildSource, cfg *BuildConfig) *AppBuildConfig {
	appCfg := &AppBuildConfig{
		AppID:      src.AppID,
		ConfigID:   cfg.ID,
		ConfigName: cfg.Name,
		IsDefault:  src.IsDefault(cfg.ID),
		SourceType: src.SourceType,
		TagConfig:  cfg.TagConfig,
		Image:      cfg.Image,
		Creator:    cfg.Creator,
		Updater:    cfg.Updater,
		CreatedAt:  cfg.CreatedAt,
		UpdatedAt:  cfg.UpdatedAt,
	}
	if src.CodeRepo != nil || cfg.CodeRepoBuild != nil {
		appCfg.CodeRepo = &CodeRepoConfig{
			CodeRepo:            lo.FromPtr(src.CodeRepo),
			CodeRepoBuildConfig: lo.FromPtr(cfg.CodeRepoBuild),
		}
	}
	if src.PipelineID != "" || cfg.PipelineBuild != nil {
		appCfg.Pipeline = &PipelineConfig{
			PipelineID: src.PipelineID,
			Params:     lo.FromPtr(cfg.PipelineBuild).Params,
		}
	}
	return appCfg
}

// split 拆成构建来源与构建配置两部分，分别写入各自的集合
func (c *AppBuildConfig) split() (*BuildSource, *BuildConfig) {
	src := &BuildSource{AppID: c.AppID, SourceType: c.SourceType}
	cfg := &BuildConfig{
		ID:        c.ConfigID,
		AppID:     c.AppID,
		Name:      c.ConfigName,
		TagConfig: c.TagConfig,
		Image:     c.Image,
	}
	if c.CodeRepo != nil {
		src.CodeRepo = lo.ToPtr(c.CodeRepo.CodeRepo)
		cfg.CodeRepoBuild = lo.ToPtr(c.CodeRepo.CodeRepoBuildConfig)
	}
	if c.Pipeline != nil {
		src.PipelineID = c.Pipeline.PipelineID
		cfg.PipelineBuild = &PipelineBuildConfig{Params: c.Pipeline.Params}
	}
	return src, cfg
}

// SetUserPass 设置 ImageConfig 的 username 和 password 字段，值为空时用 existingConfig 的值
// 设置完成后自动校验 Username 和 Password 的合法性
func (c *ImageConfig) SetUserPass(existingConfig *ImageConfig, username, password *string) error {
	if existingConfig != nil {
		c.Username = existingConfig.Username
		c.Password = existingConfig.Password
	}
	if username != nil {
		c.Username = *username
	}
	if password != nil {
		c.Password = *password
	}
	return credentials.ValidateOptionalUserPass(c.Username, c.Password)
}

// NormalizeImageBuildMode 返回规范化后的镜像构建方式。
//
// ImageBuildMode 为空时按 repositoryDockerfile 处理。
func NormalizeImageBuildMode(mode ImageBuildMode) ImageBuildMode {
	if mode == "" {
		return ImageBuildModeRepositoryDockerfile
	}
	return mode
}

// ErrInvalidBuildConfigID 构建配置 ID 不是合法的 ObjectID hex
var ErrInvalidBuildConfigID = errors.New("invalid build config ID")

// ParseOptionalBuildConfigID 解析可选的构建配置 ID。
// 空字符串或全空白返回 (nil, nil)；非法 hex 或全零 ObjectID 返回 ErrInvalidBuildConfigID。
func ParseOptionalBuildConfigID(raw string) (*bson.ObjectID, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	oid, err := bson.ObjectIDFromHex(trimmed)
	if err != nil {
		return nil, errors.Wrapf(ErrInvalidBuildConfigID, "parse build config id %q: %v", raw, err)
	}
	if oid.IsZero() {
		return nil, errors.Wrapf(ErrInvalidBuildConfigID, "build config id %q is zero", raw)
	}
	return &oid, nil
}
