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

// Package runtimemigrate 实现 M8（阶段 5）存量应用运行时模型的扫描、备份、条件回填、核对与条件回滚。
//
// 涉及集合：applications、app_models、app_config_file_defs、app_config_files。
// 所有操作均经 GenericStore 显式声明租户范围（跨租户读用 TenantAll，写回用 TenantOf），
// 输出与备份文件严格脱敏，不包含配置正文、环境变量值或镜像凭据。
package runtimemigrate

import (
	"time"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
)

// SchemaVersion 备份清单 JSON 的结构版本。
const SchemaVersion = 1

// Action 表示单个应用在迁移计划中的处置动作。
type Action string

const (
	// ActionBackfill 合法存量应用，可执行条件回填。
	ActionBackfill Action = "backfill"
	// ActionAlreadyMigrated 已完成新模型落库（type=bkmsApp 且 frameworkConfigVersion=1），无需写入。
	ActionAlreadyMigrated Action = "already_migrated"
	// ActionSkip 非 AppModel 应用（Helm / Agones）且无异常，跳过。
	ActionSkip Action = "skip"
	// ActionConflict 存在阻塞性冲突或数据异常，禁止自动回填。
	ActionConflict Action = "conflict"
)

// 迁移专用的额外 issue code，补充 appruntime.Inspect 之外的框架 def、残留文件内容与配置解码检查。
const (
	IssueMissingFrameworkDef           = "missing_framework_def"
	IssueMultipleFrameworkDefs         = "multiple_framework_defs"
	IssueEmptyFrameworkDefMount        = "empty_framework_def_mount"
	IssueUnexpectedFrameworkDef        = "unexpected_framework_def"
	IssueLegacyFileMetaRemaining       = "legacy_file_meta_remaining"
	IssueLegacyFileMetaMismatch        = "legacy_file_meta_mismatch"
	IssueLegacyFileContentNoCanonical  = "legacy_file_content_without_canonical"
	IssueLegacyFileContentDiffers      = "legacy_file_content_differs"
	IssueInvalidFrameworkConfig        = "invalid_framework_config"
	IssueTAFLanguageRequired           = "taf_language_required"
	IssueFrameworkConfigVersionMissing = "framework_config_version_missing"
	IssueLegacyTypeRemaining           = "legacy_type_remaining"
	IssueBackupTargetMismatch          = "backup_target_mismatch"
	IssueBackupMountPathMismatch       = "backup_mount_path_mismatch"
	IssueBackupAppMissing              = "backup_app_missing"
	IssueBackupHelmTypeChanged         = "backup_helm_type_changed"
	IssueInvalidStack                  = "invalid_stack"
	IssueOutOfCatalogLanguage          = "out_of_catalog_language"
	IssueMissingAppModelForVerify      = "missing_app_model"
)

// FileContentStatus 描述残留 workload.*Config.fileContent 与规范存储 app_config_files 的比对结果（脱敏）。
type FileContentStatus string

const (
	// FileContentNone 无残留 fileContent。
	FileContentNone FileContentStatus = ""
	// FileContentCanonicalMatches 规范存储默认文件内容与残留内容一致。
	FileContentCanonicalMatches FileContentStatus = "canonical_matches"
	// FileContentCanonicalMissing 有残留 fileContent 但规范存储无默认文件内容。
	FileContentCanonicalMissing FileContentStatus = "canonical_missing"
	// FileContentCanonicalDiffers 规范存储默认文件存在且内容与残留内容不同（当前运行时以规范存储为准）。
	FileContentCanonicalDiffers FileContentStatus = "canonical_differs"
)

// ExecutionStatus 描述单个应用在 backfill / restore 中的执行结果。
type ExecutionStatus string

const (
	StatusApplied            ExecutionStatus = "applied"
	StatusDryRun             ExecutionStatus = "dry_run"
	StatusAlreadyMigrated    ExecutionStatus = "already_migrated"
	StatusAlreadyRestored    ExecutionStatus = "already_restored"
	StatusSkipped            ExecutionStatus = "skipped"
	StatusConflict           ExecutionStatus = "conflict"
	StatusConcurrentConflict ExecutionStatus = "concurrent_conflict"
	StatusSkippedModified    ExecutionStatus = "skipped_modified"
	StatusNotApplicable      ExecutionStatus = "not_applicable"
	StatusFailed             ExecutionStatus = "failed"
)

// ScopeFilter 限定扫描、备份、回填、核对或回滚的应用范围，便于灰度小范围推进。
type ScopeFilter struct {
	WorkspaceID string   `json:"workspaceID,omitempty"`
	AppIDs      []string `json:"appIDs,omitempty"`
}

// IsEmpty 判断是否未指定任何范围过滤（即全量）。
func (f ScopeFilter) IsEmpty() bool {
	return f.WorkspaceID == "" && len(f.AppIDs) == 0
}

// PlanOptions 控制迁移计划生成行为。
type PlanOptions struct {
	// TAFLanguage 为缺少 language 的存量 TAF 应用显式指定目标语言（如 "cpp"）。
	// 为空时不猜测，缺少 language 的 TAF 应用会被标记为冲突。
	TAFLanguage string `json:"tafLanguage,omitempty"`
}

// AppRecord 单个应用从数据库加载后的完整上下文，仅在内存中使用，不直接序列化。
type AppRecord struct {
	App           *bkmsapp.Application
	Model         *appmodel.AppModel
	FrameworkDefs []appcfg.AppConfigFileDef
	// DefaultFrameworkFiles 仅当存在残留 fileContent 时加载，用于核对规范存储是否存在内容。
	DefaultFrameworkFiles []appcfg.AppConfigFile
}

// LoadResult Loader.Load 的返回值。
type LoadResult struct {
	Records []AppRecord
	// OrphanAppModelIDs 全量扫描时发现的「没有对应 Application 的孤儿 AppModel」应用 ID 列表。
	OrphanAppModelIDs []string
}

// FrameworkDefMount 脱敏后的框架配置文件 def 挂载信息。
type FrameworkDefMount struct {
	DefID     string `json:"defID"`
	Name      string `json:"name"`
	MountDir  string `json:"mountDir"`
	MountPath string `json:"mountPath"`
}

// Issue 脱敏后的诊断条目，不携带配置正文或凭据。
type Issue struct {
	Code     string            `json:"code"`
	Blocking bool              `json:"blocking"`
	Message  string            `json:"message"`
	Fields   map[string]string `json:"fields,omitempty"`
}

// AppOriginalState Application 在迁移前与技术栈相关的原始字段快照。
type AppOriginalState struct {
	Type             string `json:"type"`
	Framework        string `json:"framework,omitempty"`
	Language         string `json:"language,omitempty"`
	TrpcSpecLanguage string `json:"trpcSpecLanguage,omitempty"`
}

// WorkloadOriginalState AppModel.Workload 在迁移前与技术栈相关的原始字段快照（不含正文与环境变量）。
type WorkloadOriginalState struct {
	Present                bool           `json:"present"`
	Type                   string         `json:"type,omitempty"`
	FrameworkConfig        map[string]any `json:"frameworkConfig,omitempty"`
	FrameworkConfigVersion int            `json:"frameworkConfigVersion,omitempty"`
	TrpcConfigLanguage     string         `json:"trpcConfigLanguage,omitempty"`
	TrpcFileName           string         `json:"trpcFileName,omitempty"`
	TrpcFilePath           string         `json:"trpcFilePath,omitempty"`
	TafFileName            string         `json:"tafFileName,omitempty"`
	TafFilePath            string         `json:"tafFilePath,omitempty"`
	HasTrpcFileContent     bool           `json:"hasTrpcFileContent,omitempty"`
	HasTafFileContent      bool           `json:"hasTafFileContent,omitempty"`
}

// OriginalState 迁移前的脱敏字段快照，同时作为 backfill 条件更新与 restore 条件回滚的依据。
type OriginalState struct {
	App               AppOriginalState      `json:"app"`
	Workload          WorkloadOriginalState `json:"workload"`
	FrameworkDefs     []FrameworkDefMount   `json:"frameworkDefs,omitempty"`
	FileContentStatus FileContentStatus     `json:"fileContentStatus,omitempty"`
}

// TargetState 迁移后的目标字段值（仅包含 M8 写入的新模型字段，不清理旧字段）。
type TargetState struct {
	AppType                string         `json:"appType"`
	Framework              string         `json:"framework"`
	Language               string         `json:"language"`
	FrameworkConfig        map[string]any `json:"frameworkConfig"`
	FrameworkConfigVersion int            `json:"frameworkConfigVersion"`
}

// AppPlan 单个应用的扫描与迁移计划。
type AppPlan struct {
	AppID       string             `json:"appID"`
	TenantID    string             `json:"tenantID"`
	WorkspaceID string             `json:"workspaceID"`
	AppName     string             `json:"appName"`
	Action      Action             `json:"action"`
	Sources     appruntime.Sources `json:"sources,omitempty"`
	Original    OriginalState      `json:"original"`
	Target      *TargetState       `json:"target,omitempty"`
	Issues      []Issue            `json:"issues,omitempty"`
}

// Blocking 返回是否存在阻塞迁移的诊断条目。
func (p AppPlan) Blocking() bool {
	for _, issue := range p.Issues {
		if issue.Blocking {
			return true
		}
	}
	return false
}

// ScanSample 脱敏后的异常/关注样本行，用于 scan 汇总输出。
type ScanSample struct {
	AppID              string            `json:"appID"`
	WorkspaceID        string            `json:"workspaceID"`
	PersistedType      string            `json:"persistedType"`
	Action             Action            `json:"action"`
	TargetFramework    string            `json:"targetFramework,omitempty"`
	TargetLanguage     string            `json:"targetLanguage,omitempty"`
	IssueCodes         []string          `json:"issueCodes,omitempty"`
	FrameworkDefCount  int               `json:"frameworkDefCount"`
	HasTrpcFileContent bool              `json:"hasTrpcFileContent,omitempty"`
	HasTafFileContent  bool              `json:"hasTafFileContent,omitempty"`
	FileContentStatus  FileContentStatus `json:"fileContentStatus,omitempty"`
}

// ScanSummary M8 扫描盘点汇总，可直接用于填写阶段 0 文档 §7.3 及上线前核对。
type ScanSummary struct {
	Total                 int            `json:"total"`
	ByPersistedType       map[string]int `json:"byPersistedType"`
	ByAction              map[Action]int `json:"byAction"`
	ByTargetFramework     map[string]int `json:"byTargetFramework"`
	ByTargetLanguage      map[string]int `json:"byTargetLanguage"`
	ByIssue               map[string]int `json:"byIssue"`
	Blocking              int            `json:"blocking"`
	OrphanAppModelIDs     []string       `json:"orphanAppModelIDs,omitempty"`
	FrameworkDefAnomalies int            `json:"frameworkDefAnomalies"`
	LegacyFileMetaApps    int            `json:"legacyFileMetaApps"`
	LegacyFileContentApps int            `json:"legacyFileContentApps"`
	EmptyWorkloadTypeApps int            `json:"emptyWorkloadTypeApps"`
	Samples               []ScanSample   `json:"samples,omitempty"`
}

// MigrationPlan 完整的扫描与迁移计划。
type MigrationPlan struct {
	Filter  ScopeFilter `json:"filter"`
	Options PlanOptions `json:"options"`
	Summary ScanSummary `json:"summary"`
	Plans   []AppPlan   `json:"plans"`
}

// BackupEntry 备份清单中的单条记录（与 AppPlan 同构，用于落盘、回填、核对与条件回滚）。
type BackupEntry = AppPlan

// BackupManifest 落盘的记录级备份与迁移清单。
type BackupManifest struct {
	SchemaVersion int           `json:"schemaVersion"`
	CreatedAt     time.Time     `json:"createdAt"`
	Filter        ScopeFilter   `json:"filter"`
	Options       PlanOptions   `json:"options"`
	Summary       ScanSummary   `json:"summary"`
	Entries       []BackupEntry `json:"entries"`
}

// BackfillOptions 控制回填执行。
type BackfillOptions struct {
	Execute        bool
	BatchSize      int
	Limit          int
	StopOnError    bool
	FailOnConflict bool
}

// BackfillItemResult 单应用回填结果。
type BackfillItemResult struct {
	AppID           string          `json:"appID"`
	TenantID        string          `json:"tenantID"`
	WorkspaceID     string          `json:"workspaceID"`
	Status          ExecutionStatus `json:"status"`
	Reason          string          `json:"reason,omitempty"`
	TargetFramework string          `json:"targetFramework,omitempty"`
	TargetLanguage  string          `json:"targetLanguage,omitempty"`
	Compensated     bool            `json:"compensated,omitempty"`
}

// BackfillReport 回填执行汇总报告。
type BackfillReport struct {
	Execute            bool                    `json:"execute"`
	BatchSize          int                     `json:"batchSize"`
	Limit              int                     `json:"limit,omitempty"`
	TotalConsidered    int                     `json:"totalConsidered"`
	PlannedBackfill    int                     `json:"plannedBackfill"`
	Applied            int                     `json:"applied"`
	DryRun             int                     `json:"dryRun"`
	AlreadyMigrated    int                     `json:"alreadyMigrated"`
	Skipped            int                     `json:"skipped"`
	Conflicts          int                     `json:"conflicts"`
	ConcurrentConflict int                     `json:"concurrentConflict"`
	Failed             int                     `json:"failed"`
	Items              []BackfillItemResult    `json:"items"`
	ByStatus           map[ExecutionStatus]int `json:"byStatus"`
}

// VerifyFailure 核对失败明细条目。
type VerifyFailure struct {
	AppID   string            `json:"appID"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// VerifyReport 迁移后核对报告。
type VerifyReport struct {
	Passed                   bool            `json:"passed"`
	TotalApps                int             `json:"totalApps"`
	VerifiedBKMSApps         int             `json:"verifiedBKMSApps"`
	HelmAgonesApps           int             `json:"helmAgonesApps"`
	RemainingLegacyApps      int             `json:"remainingLegacyApps"`
	ConflictApps             int             `json:"conflictApps"`
	OutOfCatalogLanguageApps int             `json:"outOfCatalogLanguageApps"`
	FrameworkDefViolations   int             `json:"frameworkDefViolations"`
	BackupTargetCount        int             `json:"backupTargetCount,omitempty"`
	BackupVerifiedCount      int             `json:"backupVerifiedCount,omitempty"`
	MountPathMismatches      int             `json:"mountPathMismatches,omitempty"`
	ByFramework              map[string]int  `json:"byFramework"`
	ByLanguage               map[string]int  `json:"byLanguage"`
	Failures                 []VerifyFailure `json:"failures,omitempty"`
}

// RestoreOptions 控制条件回滚执行。
type RestoreOptions struct {
	Execute     bool
	Filter      ScopeFilter
	BatchSize   int
	Limit       int
	StopOnError bool
}

// RestoreItemResult 单应用回滚结果。
type RestoreItemResult struct {
	AppID       string          `json:"appID"`
	TenantID    string          `json:"tenantID"`
	WorkspaceID string          `json:"workspaceID"`
	Status      ExecutionStatus `json:"status"`
	Reason      string          `json:"reason,omitempty"`
	Compensated bool            `json:"compensated,omitempty"`
}

// RestoreReport 条件回滚汇总报告。
type RestoreReport struct {
	Execute         bool                    `json:"execute"`
	BatchSize       int                     `json:"batchSize"`
	Limit           int                     `json:"limit,omitempty"`
	TotalEntries    int                     `json:"totalEntries"`
	Applied         int                     `json:"applied"`
	DryRun          int                     `json:"dryRun"`
	AlreadyRestored int                     `json:"alreadyRestored"`
	SkippedModified int                     `json:"skippedModified"`
	NotApplicable   int                     `json:"notApplicable"`
	Failed          int                     `json:"failed"`
	Items           []RestoreItemResult     `json:"items"`
	ByStatus        map[ExecutionStatus]int `json:"byStatus"`
}
