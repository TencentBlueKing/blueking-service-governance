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
	"strings"
	"time"
	"unicode/utf8"

	"github.com/distribution/reference"
	"github.com/pkg/errors"
	"github.com/samber/lo"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/validators" // register global validators
)

const (
	platformBuildConfigField       = "buildConfig.repoBuildConfig.platformBuildConfig"
	platformBuildCommandsField     = platformBuildConfigField + ".commands"
	platformBuildExtraFilesField   = platformBuildConfigField + ".extraFiles"
	platformBuildArtifactDirField  = platformBuildConfigField + ".artifactDir"
	repoBuildConfigDockerfileField = "buildConfig.repoBuildConfig.dockerfile"
	repoBuildConfigSourceDirField  = "buildConfig.repoBuildConfig.sourceDir"
	// 前端字段名仍是 dockerBuildArgs
	repoBuildConfigBuildArgsField = "buildConfig.repoBuildConfig.dockerBuildArgs"
)

// AppURIInput is the path input for APIs scoped by application.
type AppURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,max=63,uri_slug"`
}

// CustomTagOptsInput is the JSON representation of custom tag options.
type CustomTagOptsInput struct {
	// 自定义前缀
	Prefix string `json:"prefix" binding:"omitempty,max=16"`
	// 是否拼接代码版本
	WithRevision bool `json:"withRevision"`
	// 是否拼接构建时间
	WithBuildTime bool `json:"withBuildTime"`
}

// TagConfigInput is the JSON representation of image tag config.
type TagConfigInput struct {
	// Tag 生成策略：semver 或 custom
	Type string `json:"type" binding:"required,oneof=semver custom"`
	// 自定义 Tag 配置，仅当 type=custom 时生效
	CustomOpts *CustomTagOptsInput `json:"customOpts,omitempty"`
}

// ToModel 转为 TagConfig；自定义选项须能拼出可用 Tag
func (t *TagConfigInput) ToModel() (imagebuild.TagConfig, error) {
	if t == nil {
		return imagebuild.TagConfig{}, nil
	}
	tagCfg := imagebuild.TagConfig{Type: imagebuild.VersionType(t.Type)}
	if t.Type != string(imagebuild.VersionTypeCustom) || t.CustomOpts == nil {
		return tagCfg, nil
	}
	opts := t.CustomOpts
	if len(opts.Prefix) > imagebuild.MaxCustomTagPrefixLength {
		return tagCfg, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("custom image tag prefix must be at most %d characters"),
			imagebuild.MaxCustomTagPrefixLength,
		)
	}
	if !opts.WithRevision && !opts.WithBuildTime && opts.Prefix == "" {
		return tagCfg, bkerrs.New(
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("custom image tag must include a prefix, revision, or build time"),
		)
	}
	tagCfg.CustomOpts = &imagebuild.CustomTagOpts{
		Prefix:        opts.Prefix,
		WithRevision:  opts.WithRevision,
		WithBuildTime: opts.WithBuildTime,
	}
	return tagCfg, nil
}

// RepositoryBuildConfigInput is the JSON representation of source repo build config.
type RepositoryBuildConfigInput struct {
	// 代码源名称，取值见 code-repositories/source-providers 接口
	Type string `json:"type" binding:"required,max=32"`
	// 默认构建分支
	DefaultBranch string `json:"defaultBranch" binding:"required,min=1,max=255"`
	// 代码库别名，仅 bkci_git 代码源使用
	RepoAlias string `json:"repoAlias" binding:"omitempty,max=256"`
	// 代码仓库地址
	RepoURL string `json:"repoURL" binding:"required,min=1,max=512,url"`
	// 仓库账号，仅 bare_git 代码源使用，公开仓库不填
	Username string `json:"username" binding:"omitempty,max=128"`
	// 仓库密码，仅 bare_git 代码源使用，账号不变时不传则沿用已保存的
	Password string `json:"password" binding:"omitempty,max=256"`
	// 构建目录，空表示仓库根目录；非空时必须是仓库内相对路径，不能以 / 开头，也不能包含 .. 路径段
	SourceDir string `json:"sourceDir" binding:"omitempty,max=64"`
	// Dockerfile 路径，空表示默认路径。仅 imageBuildMode=repositoryDockerfile 时有效
	Dockerfile string `json:"dockerfile" binding:"omitempty,max=64"`
	// DockerBuildArgs Docker 构建参数
	DockerBuildArgs map[string]string `json:"dockerBuildArgs"`
	// ImageBuildMode 镜像构建方式：repositoryDockerfile 表示使用仓库 Dockerfile，platform 表示平台通用构建
	ImageBuildMode string `json:"imageBuildMode" binding:"omitempty,oneof=platform repositoryDockerfile"`
	// PlatformBuildConfig 平台通用构建配置，仅 imageBuildMode=platform 时有效；Dockerfile 是流水线内部中间产物
	PlatformBuildConfig *PlatformBuildConfigInput `json:"platformBuildConfig"`
}

// UsesNewImageBuildMode returns true when the request uses the new image build mode field.
func (r *RepositoryBuildConfigInput) UsesNewImageBuildMode() bool {
	return r != nil && r.ImageBuildMode != ""
}

// EffectiveImageBuildMode returns the image build mode selected by current input.
func (r *RepositoryBuildConfigInput) EffectiveImageBuildMode() imagebuild.ImageBuildMode {
	if r == nil {
		return imagebuild.ImageBuildModeRepositoryDockerfile
	}
	return r.options().EffectiveImageBuildMode()
}

// ValidatePlatformBuildConfig validates image build mode related input fields.
func (r *RepositoryBuildConfigInput) ValidatePlatformBuildConfig() error {
	return r.options().ValidatePlatformBuildConfig()
}

// ToModel converts RepositoryBuildConfigInput to imagebuild.CodeRepoConfig.
func (r *RepositoryBuildConfigInput) ToModel() (*imagebuild.CodeRepoConfig, error) {
	buildCfg, err := r.options().ToModel()
	if err != nil {
		return nil, err
	}
	repo, err := r.repo().ToModel()
	if err != nil {
		return nil, err
	}
	return &imagebuild.CodeRepoConfig{CodeRepo: *repo, CodeRepoBuildConfig: *buildCfg}, nil
}

func (r *RepositoryBuildConfigInput) repo() *CodeRepoInput {
	return &CodeRepoInput{
		Type:      r.Type,
		RepoAlias: r.RepoAlias,
		RepoURL:   r.RepoURL,
		Username:  r.Username,
		Password:  r.Password,
	}
}

func (r *RepositoryBuildConfigInput) options() *RepositoryBuildOptionsInput {
	return &RepositoryBuildOptionsInput{
		DefaultBranch:       r.DefaultBranch,
		SourceDir:           r.SourceDir,
		Dockerfile:          r.Dockerfile,
		DockerBuildArgs:     r.DockerBuildArgs,
		ImageBuildMode:      r.ImageBuildMode,
		PlatformBuildConfig: r.PlatformBuildConfig,
	}
}

// CodeRepoInput 构建来源上的代码库入参
type CodeRepoInput struct {
	// 代码源名称，取值见 code-repositories/source-providers 接口
	Type string `json:"type" binding:"required,max=32"`
	// 代码库别名，仅 bkci_git 代码源使用
	RepoAlias string `json:"repoAlias" binding:"omitempty,max=256"`
	// 代码仓库地址
	RepoURL string `json:"repoURL" binding:"required,min=1,max=512,url"`
	// 仓库账号，仅 bare_git 代码源使用，公开仓库不填
	Username string `json:"username" binding:"omitempty,max=128"`
	// 仓库密码，仅 bare_git 代码源使用，账号不变时不传则沿用已保存的
	Password string `json:"password" binding:"omitempty,max=256"`
}

// ToModel 转为 CodeRepo
func (r *CodeRepoInput) ToModel() (*imagebuild.CodeRepo, error) {
	provider, err := sourcectl.Resolve(r.Type)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve source provider of code repository %s", r.RepoURL)
	}
	repoAlias, err := coderepo.ResolveAlias(provider, r.RepoURL, r.RepoAlias)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve alias of code repository %s", r.RepoURL)
	}
	return &imagebuild.CodeRepo{
		Type:      imagebuild.RepositoryType(provider.Name),
		RepoAlias: repoAlias,
		RepoURL:   r.RepoURL,
		Username:  r.Username,
		Password:  r.Password,
	}, nil
}

// RepositoryBuildOptionsInput 单份配置的代码仓库构建选项
type RepositoryBuildOptionsInput struct {
	// 默认构建分支
	DefaultBranch string `json:"defaultBranch" binding:"required,min=1,max=255"`
	// 构建目录，空表示仓库根目录；非空时必须是仓库内相对路径，不能以 / 开头，也不能包含 .. 路径段
	SourceDir string `json:"sourceDir" binding:"omitempty,max=64"`
	// Dockerfile 路径，空表示默认路径。仅 imageBuildMode=repositoryDockerfile 时有效
	Dockerfile string `json:"dockerfile" binding:"omitempty,max=64"`
	// DockerBuildArgs Docker 构建参数
	DockerBuildArgs map[string]string `json:"dockerBuildArgs"`
	// ImageBuildMode 镜像构建方式：repositoryDockerfile 表示使用仓库 Dockerfile，platform 表示平台通用构建
	ImageBuildMode string `json:"imageBuildMode" binding:"omitempty,oneof=platform repositoryDockerfile"`
	// PlatformBuildConfig 平台通用构建配置，仅 imageBuildMode=platform 时有效；Dockerfile 是流水线内部中间产物
	PlatformBuildConfig *PlatformBuildConfigInput `json:"platformBuildConfig"`
}

// EffectiveImageBuildMode 当前入参选定的镜像构建方式
func (r *RepositoryBuildOptionsInput) EffectiveImageBuildMode() imagebuild.ImageBuildMode {
	if r.ImageBuildMode != "" {
		return imagebuild.NormalizeImageBuildMode(imagebuild.ImageBuildMode(r.ImageBuildMode))
	}
	if r.PlatformBuildConfig != nil {
		return imagebuild.ImageBuildModePlatform
	}
	return imagebuild.ImageBuildModeRepositoryDockerfile
}

// ToModel 转为 CodeRepoBuildConfig
func (r *RepositoryBuildOptionsInput) ToModel() (*imagebuild.CodeRepoBuildConfig, error) {
	if err := ValidateRepositorySourceDir(repoBuildConfigSourceDirField, r.SourceDir); err != nil {
		return nil, err
	}
	if err := r.ValidatePlatformBuildConfig(); err != nil {
		return nil, err
	}
	buildCfg := imagebuild.CodeRepoBuildConfig{
		SourceDir:           r.SourceDir,
		Dockerfile:          r.Dockerfile,
		DockerBuildArgs:     r.DockerBuildArgs,
		DefaultBranch:       r.DefaultBranch,
		ImageBuildMode:      r.EffectiveImageBuildMode(),
		PlatformBuildConfig: r.PlatformBuildConfig.ToModel(),
	}
	if err := (&imagebuild.CodeRepoConfig{CodeRepoBuildConfig: buildCfg}).ValidateDockerBuildArgs(); err != nil {
		return nil, errors.Wrap(err, repoBuildConfigBuildArgsField)
	}
	return &buildCfg, nil
}

// ValidatePlatformBuildConfig 校验镜像构建方式相关字段
func (r *RepositoryBuildOptionsInput) ValidatePlatformBuildConfig() error {
	mode := r.EffectiveImageBuildMode()
	switch mode {
	case imagebuild.ImageBuildModePlatform:
		if r.Dockerfile != "" {
			return errors.Errorf(
				"%s must be empty when imageBuildMode is platform",
				repoBuildConfigDockerfileField,
			)
		}
		if r.PlatformBuildConfig == nil {
			return errors.New(platformBuildConfigField + " is required")
		}
		return r.PlatformBuildConfig.Validate()
	case imagebuild.ImageBuildModeRepositoryDockerfile:
		if r.PlatformBuildConfig != nil {
			return errors.Errorf(
				"%s must be empty when imageBuildMode is repositoryDockerfile",
				platformBuildConfigField,
			)
		}
		return nil
	default:
		return errors.Errorf("unsupported image build mode: %s", mode)
	}
}

// ValidateRepositorySourceDir 校验代码仓库构建目录必须位于仓库内部
//
// 空字符串表示仓库根目录；非空时只允许仓库内相对路径，不允许绝对路径或包含 .. 路径段，避免构建路径逃逸
func ValidateRepositorySourceDir(field, sourceDir string) error {
	if sourceDir == "" {
		return nil
	}
	if strings.HasPrefix(sourceDir, "/") {
		return errors.Errorf("%s must be a relative path inside repository", field)
	}
	if strings.Contains(sourceDir, "..") {
		return errors.Errorf("%s must not contain '..' path segment", field)
	}
	return nil
}

// PlatformBuildConfigInput is the JSON representation of platform build config.
type PlatformBuildConfigInput struct {
	// 构建阶段基础镜像；python 只有运行阶段，可留空
	BuilderImage string `json:"builderImage"`
	// 运行阶段基础镜像
	RunnerImage string `json:"runnerImage"`
	// 构建产物目录，可选，构建命令可通过 ${BKMS_ARTIFACT_DIR} 引用。
	// go / cpp：为空时默认 /out，目录内全部内容会拷贝到运行镜像的 /app。
	// python：为空时默认 /app，源码整体拷入该目录并以它作为工作目录。
	// 必须是绝对路径、不能是根目录、不能包含 .. 路径段，
	// 只允许字母、数字和 . _ - /，最长 128；保存时会去掉末尾 / 等冗余写法
	ArtifactDir string `json:"artifactDir"`
	// 命令配置
	Commands *BuildCommandsInput `json:"commands"`
	// 打包额外文件路径，相对构建目录；空列表表示不额外拷贝。
	// python 会把源码整体拷入产物目录，额外文件随源码落在产物目录下，不再单独拷贝
	ExtraFiles []string `json:"extraFiles"`
}

// Validate validates platform build input fields.
func (c *PlatformBuildConfigInput) Validate() error {
	if c == nil {
		return errors.New(platformBuildConfigField + " is required")
	}

	if err := ValidatePlatformBuildExtraFiles(platformBuildExtraFilesField, c.ExtraFiles); err != nil {
		return errors.Wrap(err, "validate platform build extra files")
	}

	// 产物目录会拼进生成的 Dockerfile，保存前必须挡住非法值，不落库
	if _, err := imagebuild.NormalizePlatformBuildArtifactDir(c.ArtifactDir); err != nil {
		return errors.Wrapf(err, "%s %q", platformBuildArtifactDirField, c.ArtifactDir)
	}

	return c.Commands.Validate()
}

// ToModel converts PlatformBuildConfigInput to imagebuild.PlatformBuildConfig.
func (c *PlatformBuildConfigInput) ToModel() *imagebuild.PlatformBuildConfig {
	if c == nil {
		return nil
	}
	var commands *imagebuild.BuildCommands
	if c.Commands != nil {
		commands = c.Commands.ToModel()
	}

	// 调用方已经通过 Validate 校验过，这里只取规范化结果；万一未校验就转换，
	// 非法值会被丢弃为空串（按默认值生效），不会把非法路径写入模型
	artifactDir, _ := imagebuild.NormalizePlatformBuildArtifactDir(c.ArtifactDir)

	return &imagebuild.PlatformBuildConfig{
		BuilderImage: c.BuilderImage,
		RunnerImage:  c.RunnerImage,
		ArtifactDir:  artifactDir,
		Commands:     commands,
		ExtraFiles:   normalizePlatformBuildExtraFiles(c.ExtraFiles),
	}
}

// BuildCommandsInput is the JSON representation of platform build commands.
type BuildCommandsInput struct {
	// 编译前置命令列表
	PreBuild []string `json:"preBuild"`
	// 编译命令列表
	Build []string `json:"build"`
	// 运行环境命令列表
	RuntimeEnv []string `json:"runtimeEnv"`
	// 启动命令。留空时镜像入口为 /app/<镜像名>；填写后入口为 shell 形式
	Start string `json:"start"`
}

// Validate validates platform build command input fields.
func (c *BuildCommandsInput) Validate() error {
	if c == nil {
		return nil
	}

	if err := ValidatePlatformBuildCommands(platformBuildCommandsField, "preBuild", c.PreBuild); err != nil {
		return err
	}

	if err := ValidatePlatformBuildCommands(platformBuildCommandsField, "build", c.Build); err != nil {
		return err
	}

	if err := ValidatePlatformBuildCommands(platformBuildCommandsField, "runtimeEnv", c.RuntimeEnv); err != nil {
		return err
	}

	if err := ValidatePlatformBuildStart(platformBuildCommandsField+".start", c.Start); err != nil {
		return err
	}

	return nil
}

// ToModel converts BuildCommandsInput to imagebuild.BuildCommands.
func (c *BuildCommandsInput) ToModel() *imagebuild.BuildCommands {
	if c == nil {
		return nil
	}
	return &imagebuild.BuildCommands{
		PreBuild:   c.PreBuild,
		Build:      c.Build,
		RuntimeEnv: c.RuntimeEnv,
		Start:      c.Start,
	}
}

// ValidatePlatformBuildCommands validates platform build command list input.
func ValidatePlatformBuildCommands(prefix, field string, commands []string) error {
	if len(commands) > imagebuild.MaxPlatformBuildCommandCount {
		return errors.Errorf(
			"%s.%s length must not exceed %d",
			prefix, field, imagebuild.MaxPlatformBuildCommandCount,
		)
	}
	for i, command := range commands {
		if strings.TrimSpace(command) == "" {
			return errors.Errorf("%s.%s[%d] is required", prefix, field, i)
		}
		if len(command) > imagebuild.MaxPlatformBuildCommandLen {
			return errors.Errorf(
				"%s.%s[%d] length must not exceed %d",
				prefix, field, i, imagebuild.MaxPlatformBuildCommandLen,
			)
		}
		if strings.ContainsAny(command, "\r\n") {
			return errors.Errorf("%s.%s[%d] must not contain newline characters", prefix, field, i)
		}
	}
	return nil
}

// platformBuildExtraFileUnsafeChars 会拆坏未加引号的 Dockerfile COPY，或被当成指令选项 / 续行
const platformBuildExtraFileUnsafeChars = " \t\\#$\"'"

// ValidatePlatformBuildExtraFiles 校验平台通用构建打包额外文件路径
//
// 空列表表示不额外拷贝；不访问仓库、不检查文件是否存在。每条 trim 后必须是构建目录内相对路径
func ValidatePlatformBuildExtraFiles(field string, extraFiles []string) error {
	if len(extraFiles) > imagebuild.MaxPlatformBuildExtraFileCount {
		return errors.Errorf("%s length must not exceed %d", field, imagebuild.MaxPlatformBuildExtraFileCount)
	}
	seen := make(map[string]struct{}, len(extraFiles))
	for i, extraFile := range extraFiles {
		path := strings.TrimSpace(extraFile)
		if path == "" {
			return errors.Errorf("%s[%d] is required", field, i)
		}
		if utf8.RuneCountInString(path) > imagebuild.MaxPlatformBuildExtraFileLen {
			return errors.Errorf(
				"%s[%d] length must not exceed %d",
				field, i, imagebuild.MaxPlatformBuildExtraFileLen,
			)
		}
		if strings.ContainsAny(path, "\r\n") {
			return errors.Errorf("%s[%d] must not contain newline characters", field, i)
		}
		if strings.ContainsAny(path, platformBuildExtraFileUnsafeChars) {
			return errors.Errorf("%s[%d] must not contain whitespace or Dockerfile-unsafe characters", field, i)
		}
		if strings.HasPrefix(path, "-") {
			return errors.Errorf("%s[%d] must not start with '-'", field, i)
		}
		if path == "." || path == "./" {
			return errors.Errorf("%s[%d] must not copy the entire build context", field, i)
		}
		if strings.HasPrefix(path, "/") {
			return errors.Errorf("%s[%d] must not start with '/'", field, i)
		}
		if strings.Contains(path, "..") {
			return errors.Errorf("%s[%d] must not contain '..'", field, i)
		}
		if _, ok := seen[path]; ok {
			return errors.Errorf("%s[%d] is duplicated", field, i)
		}
		seen[path] = struct{}{}
	}
	return nil
}

// normalizePlatformBuildExtraFiles 去掉路径首尾空白；空列表归一为 nil，配合 omitempty 不落库
func normalizePlatformBuildExtraFiles(extraFiles []string) []string {
	if len(extraFiles) == 0 {
		return nil
	}
	return lo.Map(extraFiles, func(extraFile string, _ int) string {
		return strings.TrimSpace(extraFile)
	})
}

// ValidatePlatformBuildStart validates platform build start command input.
func ValidatePlatformBuildStart(field, command string) error {
	if command == "" {
		return nil
	}
	if strings.TrimSpace(command) == "" {
		return errors.New(field + " must not be blank")
	}
	if len(command) > imagebuild.MaxPlatformBuildCommandLen {
		return errors.Errorf("%s length must not exceed %d", field, imagebuild.MaxPlatformBuildCommandLen)
	}
	if strings.ContainsAny(command, "\r\n") {
		return errors.Errorf("%s must not contain newline characters", field)
	}
	return nil
}

// ImageBuildConfigInput is the JSON representation of image build config.
type ImageBuildConfigInput struct {
	// 镜像名称，不包含 Tag
	Name string `json:"name" binding:"required,min=1,max=512"`
	// 复用当前空间仓库凭证，不填时使用自定义凭证或匿名访问
	UseWorkspaceCredential bool `json:"useWorkspaceCredential,omitempty"`
	// 镜像仓库用户名
	Username *string `json:"username,omitempty" binding:"omitempty,max=64"`
	// 镜像仓库密码
	Password *string `json:"password,omitempty" binding:"omitempty,max=64"`
}

// parseImageRepositoryName 校验仓库名语法。部分镜像源路径区分大小写，解析库只接受小写，
// 因此用小写副本做格式检查，调用方仍保存原始输入。
func parseImageRepositoryName(name string) (reference.Named, error) {
	return reference.ParseNormalizedNamed(strings.ToLower(name))
}

// ToModel 创建和编辑都只接受仓库名，部署时再拼接用户选定的 Tag
func (in *ImageBuildConfigInput) ToModel(previous *imagebuild.ImageConfig) (*imagebuild.ImageConfig, error) {
	named, err := parseImageRepositoryName(in.Name)
	if err != nil {
		return nil, errors.Wrap(err, "parse image repository name")
	}
	if !reference.IsNameOnly(named) {
		return nil, errors.New("image repository must not include a tag or digest")
	}

	// 切换为空间模式时不继承应用原有账密，集群继续引用空间级 Secret。
	if in.UseWorkspaceCredential {
		return &imagebuild.ImageConfig{Name: in.Name, UseWorkspaceCredential: true}, nil
	}

	// 仅同一仓库主机和账号可省略密码；切换主机或账号时需重新填写，或显式清空两项
	if previous != nil && previous.Username != "" && in.Password == nil {
		old, parseErr := parseImageRepositoryName(previous.Name)
		if parseErr != nil || reference.Domain(old) != reference.Domain(named) ||
			(in.Username != nil && *in.Username != previous.Username) {
			return nil, errors.New("image registry host or username changed; re-enter credentials")
		}
	}

	image := &imagebuild.ImageConfig{Name: in.Name}
	if err = image.SetUserPass(previous, in.Username, in.Password); err != nil {
		return nil, errors.Wrap(err, "validate image registry credentials")
	}
	return image, nil
}

// PipelineBuildConfigInput is the JSON representation of pipeline build config.
type PipelineBuildConfigInput struct {
	// 蓝盾流水线 ID
	PipelineID string `json:"pipelineID" binding:"required,min=1"`
	// 流水线额外参数
	Params map[string]string `json:"params"`
}

// UpdateBuildConfigInput is the JSON body for updating build config.
type UpdateBuildConfigInput struct {
	// 构建来源：codeRepository / imageRegistry / pipeline
	SourceType string `json:"sourceType" binding:"required,oneof=codeRepository imageRegistry pipeline"`
	// 镜像 Tag 配置
	TagConfig *TagConfigInput `json:"tagConfig,omitempty"`
	// 代码仓库构建配置
	CodeRepo *RepositoryBuildConfigInput `json:"codeRepo,omitempty"`
	// 镜像仓库配置
	Image *ImageBuildConfigInput `json:"image,omitempty"`
	// 蓝盾流水线配置
	Pipeline *PipelineBuildConfigInput `json:"pipeline,omitempty"`
}

// CustomTagOptsOutput is the JSON representation of custom tag options.
type CustomTagOptsOutput struct {
	// 自定义前缀
	Prefix string `json:"prefix"`
	// 是否拼接代码版本
	WithRevision bool `json:"withRevision"`
	// 是否拼接构建时间
	WithBuildTime bool `json:"withBuildTime"`
}

// TagConfigOutput is the JSON representation of image tag config.
type TagConfigOutput struct {
	// Tag 生成策略
	Type string `json:"type"`
	// 自定义 Tag 配置
	CustomOpts *CustomTagOptsOutput `json:"customOpts,omitempty"`
}

// RepositoryBuildConfigOutputObj is the JSON representation of source repo build config.
type RepositoryBuildConfigOutputObj struct {
	// 代码仓库类型
	Type string `json:"type"`
	// 蓝盾侧仓库别名
	RepoAlias string `json:"repoAlias"`
	// 代码仓库地址
	RepoURL string `json:"repoURL"`
	// 构建目录
	SourceDir string `json:"sourceDir"`
	// Dockerfile 路径，仅 imageBuildMode=repositoryDockerfile 时有效
	Dockerfile string `json:"dockerfile"`
	// DockerBuildArgs Docker 构建参数
	DockerBuildArgs map[string]string `json:"dockerBuildArgs,omitempty"`
	// 默认构建分支
	DefaultBranch string `json:"defaultBranch"`
	// ImageBuildMode 镜像构建方式：repositoryDockerfile 表示使用仓库 Dockerfile，platform 表示平台通用构建
	ImageBuildMode string `json:"imageBuildMode"`
	// PlatformBuildConfig 平台通用构建配置，仅 imageBuildMode=platform 时返回
	PlatformBuildConfig *PlatformBuildConfigOutputObj `json:"platformBuildConfig,omitempty"`
}

// PlatformBuildConfigOutputObj is the JSON representation of platform build config.
type PlatformBuildConfigOutputObj struct {
	// 构建阶段基础镜像
	BuilderImage string `json:"builderImage"`
	// 运行阶段基础镜像
	RunnerImage string `json:"runnerImage"`
	// 构建产物目录，原样返回存储值；未配置时为空串，生效值为语言默认值
	ArtifactDir string `json:"artifactDir"`
	// 命令配置
	Commands *BuildCommandsOutputObj `json:"commands,omitempty"`
	// 打包额外文件路径，相对构建目录
	ExtraFiles []string `json:"extraFiles,omitempty"`
}

// BuildCommandsOutputObj is the JSON representation of platform build commands.
type BuildCommandsOutputObj struct {
	// 编译前置命令列表
	PreBuild []string `json:"preBuild"`
	// 编译命令列表
	Build []string `json:"build"`
	// 运行环境命令列表
	RuntimeEnv []string `json:"runtimeEnv"`
	// 启动命令
	Start string `json:"start"`
}

// ImageBuildConfigOutputObj is the JSON representation of image build config.
type ImageBuildConfigOutputObj struct {
	// 镜像名称
	Name string `json:"name"`
	// 是否复用空间仓库凭证
	UseWorkspaceCredential bool `json:"useWorkspaceCredential"`
	// 镜像仓库用户名
	Username string `json:"username"`
}

// PipelineConfigOutputObj is the JSON representation of pipeline build config.
type PipelineConfigOutputObj struct {
	// 蓝盾流水线 ID
	PipelineID string `json:"pipelineID"`
	// 流水线额外参数
	Params map[string]string `json:"params,omitempty"`
}

// BuildConfigOutputObj is the JSON representation of one build config.
type BuildConfigOutputObj struct {
	// 应用 ID
	AppID string `json:"appID"`
	// 构建来源
	SourceType string `json:"sourceType"`
	// 实际执行的流水线类型
	PipelineType string `json:"pipelineType"`
	// 镜像 Tag 配置
	TagConfig *TagConfigOutput `json:"tagConfig,omitempty"`
	// 代码仓库构建配置
	CodeRepo *RepositoryBuildConfigOutputObj `json:"codeRepo,omitempty"`
	// 镜像仓库配置
	Image *ImageBuildConfigOutputObj `json:"image,omitempty"`
	// 蓝盾流水线配置
	Pipeline *PipelineConfigOutputObj `json:"pipeline,omitempty"`
	// 创建时间
	CreatedAt time.Time `json:"createdAt"`
	// 更新时间
	UpdatedAt time.Time `json:"updatedAt"`
}

// FromModel fills output fields from a build config model.
func (o *BuildConfigOutputObj) FromModel(cfg *imagebuild.AppBuildConfig) *BuildConfigOutputObj {
	if cfg == nil {
		return nil
	}

	*o = BuildConfigOutputObj{
		AppID:        cfg.AppID,
		SourceType:   string(cfg.SourceType),
		PipelineType: cfg.PipelineType(),
		TagConfig:    new(TagConfigOutput).FromModel(cfg.TagConfig),
		CreatedAt:    cfg.CreatedAt,
		UpdatedAt:    cfg.UpdatedAt,
	}
	if cfg.CodeRepo != nil {
		imageBuildMode := cfg.CodeRepo.EffectiveImageBuildMode()
		o.CodeRepo = &RepositoryBuildConfigOutputObj{
			Type:            string(cfg.CodeRepo.Type),
			RepoAlias:       cfg.CodeRepo.RepoAlias,
			RepoURL:         cfg.CodeRepo.RepoURL,
			SourceDir:       cfg.CodeRepo.SourceDir,
			Dockerfile:      cfg.CodeRepo.Dockerfile,
			DockerBuildArgs: cfg.CodeRepo.DockerBuildArgs,
			DefaultBranch:   cfg.CodeRepo.DefaultBranch,
			ImageBuildMode:  string(imageBuildMode),
		}
		if platformCfg := cfg.CodeRepo.PlatformBuildConfig; platformCfg != nil {
			o.CodeRepo.PlatformBuildConfig = &PlatformBuildConfigOutputObj{
				BuilderImage: platformCfg.BuilderImage,
				RunnerImage:  platformCfg.RunnerImage,
				ExtraFiles:   platformCfg.ExtraFiles,
				ArtifactDir:  platformCfg.ArtifactDir,
			}
			if commands := platformCfg.Commands; commands != nil {
				o.CodeRepo.PlatformBuildConfig.Commands = &BuildCommandsOutputObj{
					PreBuild:   emptySliceIfNil(commands.PreBuild),
					Build:      emptySliceIfNil(commands.Build),
					RuntimeEnv: emptySliceIfNil(commands.RuntimeEnv),
					Start:      commands.Start,
				}
			}
		}
	}
	if cfg.Image != nil {
		o.Image = &ImageBuildConfigOutputObj{
			Name:                   cfg.Image.Name,
			UseWorkspaceCredential: cfg.Image.UseWorkspaceCredential,
			Username:               cfg.Image.Username,
		}
	}
	if cfg.Pipeline != nil {
		o.Pipeline = &PipelineConfigOutputObj{
			PipelineID: cfg.Pipeline.PipelineID,
			Params:     cfg.Pipeline.Params,
		}
	}
	return o
}

// FromModel fills output fields from a tag config model.
func (o *TagConfigOutput) FromModel(cfg imagebuild.TagConfig) *TagConfigOutput {
	*o = TagConfigOutput{Type: string(cfg.Type)}
	if cfg.CustomOpts != nil {
		o.CustomOpts = &CustomTagOptsOutput{
			Prefix:        cfg.CustomOpts.Prefix,
			WithRevision:  cfg.CustomOpts.WithRevision,
			WithBuildTime: cfg.CustomOpts.WithBuildTime,
		}
	}
	return o
}

// UpdateBuildConfigOutput is the JSON response for updating build config.
type UpdateBuildConfigOutput struct {
	// 构建配置详情
	Data *BuildConfigOutputObj `json:"data"`
}

func emptySliceIfNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
