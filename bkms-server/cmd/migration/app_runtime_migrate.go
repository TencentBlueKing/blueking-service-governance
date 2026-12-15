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

package migration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/database"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

// dbOpener 打开命令所需的 MongoDB handle，单测时可注入测试库。
type dbOpener func(ctx context.Context, srvCfg string) (*mongo.Database, error)

// NewAppRuntimeMigrateCmd 创建 M8（阶段 5）存量应用运行时模型回填工具命令组。
//
// 提供五个子命令完成全流程：
//   - scan:     只读扫描存量应用、技术栈冲突、框架 def 与残留文件内容，输出脱敏盘点报告
//   - backup:   导出记录级脱敏迁移清单与回滚备份文件（JSON）
//   - backfill: 幂等、按原值条件更新的分批回填（默认 dry-run，加 --execute 落库）
//   - verify:   迁移后全量核对（无旧类型、无目录外语言、框架 def 唯一性与挂载路径一致）
//   - restore:  基于备份文件执行条件回滚，不覆盖迁移后的用户编辑（默认 dry-run，加 --execute 落库）
//
// 示例：
//
//	bkms-server app_runtime_migrate scan --srvCfg ./biz.yaml --taf-language cpp
//	bkms-server app_runtime_migrate backup --srvCfg ./biz.yaml --taf-language cpp --output ./m8-backup.json
//	bkms-server app_runtime_migrate backfill --srvCfg ./biz.yaml --backup-file ./m8-backup.json --execute
//	bkms-server app_runtime_migrate verify --srvCfg ./biz.yaml --backup-file ./m8-backup.json
//	bkms-server app_runtime_migrate restore --srvCfg ./biz.yaml --backup-file ./m8-backup.json --execute
func NewAppRuntimeMigrateCmd() *cobra.Command {
	return newAppRuntimeMigrateCmd(openMigrationDB)
}

func newAppRuntimeMigrateCmd(opener dbOpener) *cobra.Command {
	var srvCfg string

	cmd := &cobra.Command{
		Use:   "app_runtime_migrate",
		Short: "Scan, backup, backfill, verify, and restore legacy trpc/taf apps to bkmsApp (M8)",
	}
	cmd.PersistentFlags().StringVar(&srvCfg, "srvCfg", "", "server config file")
	_ = cmd.MarkPersistentFlagRequired("srvCfg")

	cmd.AddCommand(newAppRuntimeScanSubCmd(&srvCfg, opener))
	cmd.AddCommand(newAppRuntimeBackupSubCmd(&srvCfg, opener))
	cmd.AddCommand(newAppRuntimeBackfillSubCmd(&srvCfg, opener))
	cmd.AddCommand(newAppRuntimeVerifySubCmd(&srvCfg, opener))
	cmd.AddCommand(newAppRuntimeRestoreSubCmd(&srvCfg, opener))
	return cmd
}

func newAppRuntimeScanSubCmd(srvCfg *string, opener dbOpener) *cobra.Command {
	var (
		filter       runtimemigrate.ScopeFilter
		opts         runtimemigrate.PlanOptions
		sampleLimit  int
		includePlans bool
		outputPath   string
	)

	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Read-only inventory scan of tech-stack conflicts, framework defs, and backfill plan",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := runtimemigrate.ValidatePlanOptions(opts); err != nil {
				return err
			}
			ctx := auth.WithMaintenanceUser(cmd.Context())
			db, err := opener(ctx, *srvCfg)
			if err != nil {
				return err
			}
			loaded, err := runtimemigrate.NewLoader(db).Load(ctx, filter)
			if err != nil {
				return errors.Wrap(err, "load records for scan")
			}
			plan, err := runtimemigrate.BuildPlan(loaded, filter, opts, sampleLimit)
			if err != nil {
				return errors.Wrap(err, "build migration plan")
			}

			var payload any = plan.Summary
			if includePlans {
				payload = plan
			}
			return writeJSONOutput(cmd.OutOrStdout(), outputPath, payload)
		},
	}

	bindScopeFlags(cmd, &filter)
	cmd.Flags().StringVar(&opts.TAFLanguage, "taf-language", "", "explicit language for legacy TAF apps (e.g. cpp)")
	cmd.Flags().IntVar(&sampleLimit, "sample-limit", 20, "max number of anomaly samples to print")
	cmd.Flags().BoolVar(&includePlans, "include-plans", false, "include per-app migration plans in output")
	cmd.Flags().StringVar(&outputPath, "output", "", "write JSON report to file instead of stdout")
	return cmd
}

func newAppRuntimeBackupSubCmd(srvCfg *string, opener dbOpener) *cobra.Command {
	var (
		filter      runtimemigrate.ScopeFilter
		opts        runtimemigrate.PlanOptions
		sampleLimit int
		outputPath  string
	)

	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Export desensitized record-level backup and migration manifest",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := runtimemigrate.ValidatePlanOptions(opts); err != nil {
				return err
			}
			ctx := auth.WithMaintenanceUser(cmd.Context())
			db, err := opener(ctx, *srvCfg)
			if err != nil {
				return err
			}
			loaded, err := runtimemigrate.NewLoader(db).Load(ctx, filter)
			if err != nil {
				return errors.Wrap(err, "load records for backup")
			}
			plan, err := runtimemigrate.BuildPlan(loaded, filter, opts, sampleLimit)
			if err != nil {
				return errors.Wrap(err, "build migration plan for backup")
			}
			manifest := runtimemigrate.BuildBackupManifest(plan, time.Now().UTC())
			if outputPath == "" || outputPath == "-" {
				return runtimemigrate.WriteManifest(cmd.OutOrStdout(), manifest)
			}
			if err = runtimemigrate.SaveManifestFile(outputPath, manifest); err != nil {
				return err
			}
			return writeJSONOutput(cmd.OutOrStdout(), "", map[string]any{
				"backupFile": outputPath,
				"entries":    len(manifest.Entries),
				"summary":    manifest.Summary,
			})
		},
	}

	bindScopeFlags(cmd, &filter)
	cmd.Flags().StringVar(&opts.TAFLanguage, "taf-language", "", "explicit language for legacy TAF apps (e.g. cpp)")
	cmd.Flags().IntVar(&sampleLimit, "sample-limit", 20, "max number of anomaly samples in summary")
	cmd.Flags().StringVar(&outputPath, "output", "", "path to write backup manifest JSON (use '-' for stdout)")
	_ = cmd.MarkFlagRequired("output")
	return cmd
}

func newAppRuntimeBackfillSubCmd(srvCfg *string, opener dbOpener) *cobra.Command {
	var (
		filter     runtimemigrate.ScopeFilter
		planOpts   runtimemigrate.PlanOptions
		runOpts    runtimemigrate.BackfillOptions
		backupFile string
		autoBackup string
		outputPath string
	)

	cmd := &cobra.Command{
		Use:   "backfill",
		Short: "Idempotently backfill legacy trpc/taf apps to bkmsApp using conditional updates",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if backupFile != "" && autoBackup != "" {
				return errors.New("--backup-file and --auto-backup cannot be used together")
			}
			if backupFile == "" {
				if err := runtimemigrate.ValidatePlanOptions(planOpts); err != nil {
					return err
				}
			}

			ctx := auth.WithMaintenanceUser(cmd.Context())
			db, err := opener(ctx, *srvCfg)
			if err != nil {
				return err
			}

			entries, err := resolveBackfillEntries(ctx, db, filter, planOpts, backupFile, autoBackup)
			if err != nil {
				return err
			}

			report, runErr := runtimemigrate.NewBackfiller(db).Run(ctx, entries, runOpts)
			if report != nil {
				if writeErr := writeJSONOutput(cmd.OutOrStdout(), outputPath, report); writeErr != nil {
					return writeErr
				}
				if !report.Execute && outputPath == "" {
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), "dry-run only. rerun with --execute to apply backfill.")
				}
			}
			return runErr
		},
	}

	bindScopeFlags(cmd, &filter)
	cmd.Flags().
		StringVar(&planOpts.TAFLanguage, "taf-language", "", "explicit language for legacy TAF apps when scanning live")
	cmd.Flags().
		StringVar(&backupFile, "backup-file", "", "execute backfill using a previously exported backup manifest")
	cmd.Flags().StringVar(&autoBackup, "auto-backup", "", "save backup manifest to this path before running backfill")
	cmd.Flags().BoolVar(&runOpts.Execute, "execute", false, "apply writes to MongoDB; default is dry-run")
	cmd.Flags().IntVar(&runOpts.BatchSize, "batch-size", 50, "number of entries processed per batch")
	cmd.Flags().
		IntVar(&runOpts.Limit, "limit", 0, "max number of backfill apps to process in this run (0 = unlimited)")
	cmd.Flags().BoolVar(&runOpts.StopOnError, "stop-on-error", false, "stop immediately on first write error")
	cmd.Flags().
		BoolVar(&runOpts.FailOnConflict, "fail-on-conflict", false, "return non-zero exit if any conflict occurs")
	cmd.Flags().StringVar(&outputPath, "output", "", "write JSON report to file instead of stdout")
	return cmd
}

func newAppRuntimeVerifySubCmd(srvCfg *string, opener dbOpener) *cobra.Command {
	var (
		filter     runtimemigrate.ScopeFilter
		backupFile string
		outputPath string
	)

	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Verify post-backfill invariants, catalog languages, and framework def mount paths",
		RunE: func(cmd *cobra.Command, _ []string) error {
			var backup *runtimemigrate.BackupManifest
			if backupFile != "" {
				var err error
				backup, err = runtimemigrate.LoadManifestFile(backupFile)
				if err != nil {
					return err
				}
			}

			ctx := auth.WithMaintenanceUser(cmd.Context())
			db, err := opener(ctx, *srvCfg)
			if err != nil {
				return err
			}

			report, err := runtimemigrate.NewVerifier(db).Verify(ctx, filter, backup)
			if err != nil {
				return errors.Wrap(err, "verify app runtime model")
			}
			if writeErr := writeJSONOutput(cmd.OutOrStdout(), outputPath, report); writeErr != nil {
				return writeErr
			}
			if !report.Passed {
				return errors.Errorf("verification failed with %d failure(s)", len(report.Failures))
			}
			return nil
		},
	}

	bindScopeFlags(cmd, &filter)
	cmd.Flags().StringVar(&backupFile, "backup-file", "", "cross-check results against pre-migration backup manifest")
	cmd.Flags().StringVar(&outputPath, "output", "", "write JSON report to file instead of stdout")
	return cmd
}

func newAppRuntimeRestoreSubCmd(srvCfg *string, opener dbOpener) *cobra.Command {
	var (
		runOpts    runtimemigrate.RestoreOptions
		backupFile string
		outputPath string
	)

	cmd := &cobra.Command{
		Use:   "restore",
		Short: "Conditionally restore migrated apps from a backup manifest without overwriting user edits",
		RunE: func(cmd *cobra.Command, _ []string) error {
			manifest, err := runtimemigrate.LoadManifestFile(backupFile)
			if err != nil {
				return err
			}

			ctx := auth.WithMaintenanceUser(cmd.Context())
			db, err := opener(ctx, *srvCfg)
			if err != nil {
				return err
			}

			report, runErr := runtimemigrate.NewRestorer(db).Run(ctx, manifest, runOpts)
			if report != nil {
				if writeErr := writeJSONOutput(cmd.OutOrStdout(), outputPath, report); writeErr != nil {
					return writeErr
				}
				if !report.Execute && outputPath == "" {
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), "dry-run only. rerun with --execute to restore.")
				}
			}
			return runErr
		},
	}

	bindScopeFlags(cmd, &runOpts.Filter)
	cmd.Flags().StringVar(&backupFile, "backup-file", "", "path to backup manifest JSON exported before backfill")
	cmd.Flags().BoolVar(&runOpts.Execute, "execute", false, "apply rollback writes to MongoDB; default is dry-run")
	cmd.Flags().IntVar(&runOpts.BatchSize, "batch-size", 50, "number of entries processed per batch")
	cmd.Flags().IntVar(&runOpts.Limit, "limit", 0, "max number of apps to restore in this run (0 = unlimited)")
	cmd.Flags().BoolVar(&runOpts.StopOnError, "stop-on-error", false, "stop immediately on first write error")
	cmd.Flags().StringVar(&outputPath, "output", "", "write JSON report to file instead of stdout")
	_ = cmd.MarkFlagRequired("backup-file")
	return cmd
}

func resolveBackfillEntries(
	ctx context.Context,
	db *mongo.Database,
	filter runtimemigrate.ScopeFilter,
	planOpts runtimemigrate.PlanOptions,
	backupFile string,
	autoBackup string,
) ([]runtimemigrate.BackupEntry, error) {
	if backupFile != "" {
		manifest, err := runtimemigrate.LoadManifestFile(backupFile)
		if err != nil {
			return nil, err
		}
		entries, err := runtimemigrate.FilterManifestEntries(manifest.Entries, filter)
		if err != nil {
			return nil, errors.Wrap(err, "filter backup manifest entries")
		}
		return entries, nil
	}

	loaded, err := runtimemigrate.NewLoader(db).Load(ctx, filter)
	if err != nil {
		return nil, errors.Wrap(err, "load records for backfill")
	}
	plan, err := runtimemigrate.BuildPlan(loaded, filter, planOpts, 20)
	if err != nil {
		return nil, errors.Wrap(err, "build migration plan for backfill")
	}
	if autoBackup != "" {
		manifest := runtimemigrate.BuildBackupManifest(plan, time.Now().UTC())
		if err = runtimemigrate.SaveManifestFile(autoBackup, manifest); err != nil {
			return nil, errors.Wrap(err, "save auto-backup manifest")
		}
	}
	return plan.Plans, nil
}

func bindScopeFlags(cmd *cobra.Command, filter *runtimemigrate.ScopeFilter) {
	cmd.Flags().StringVar(&filter.WorkspaceID, "workspace-id", "", "only process apps in this workspace")
	cmd.Flags().
		StringSliceVar(&filter.AppIDs, "app-id", nil, "only process specific app ID(s) (repeatable or comma-separated)")
}

func openMigrationDB(ctx context.Context, srvCfg string) (*mongo.Database, error) {
	cfg, err := config.Load(ctx, srvCfg)
	if err != nil {
		return nil, errors.Wrap(err, "load config")
	}
	if err = log.InitDefaultLogger(cfg.Logging); err != nil {
		return nil, errors.Wrap(err, "init logger")
	}
	database.InitClient(ctx, cfg.Mongo)
	return database.Client().Database(database.Name()), nil
}

func writeJSONOutput(w io.Writer, outputPath string, payload any) error {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return errors.Wrap(err, "marshal json output")
	}
	data = append(data, '\n')
	if outputPath == "" || outputPath == "-" {
		_, err = w.Write(data)
		return errors.Wrap(err, "write json output")
	}
	dir := filepath.Dir(outputPath)
	if err = os.MkdirAll(dir, 0o750); err != nil {
		return errors.Wrapf(err, "create output directory %s", dir)
	}
	if err = os.WriteFile(outputPath, data, 0o600); err != nil {
		return errors.Wrapf(err, "write output file %s", outputPath)
	}
	return nil
}
