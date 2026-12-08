package appdefaults

import (
	"context"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/capability/devmode"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

// ResolvedAppSpec contains the AppSpecs selected for one new application.
type ResolvedAppSpec struct {
	// Default always contains the platform resources and update-strategy
	// baselines.
	Default appspec.AppSpec
	// Environments contains only standard environments whose type has at least
	// one rule. Platform defaults do not create environment entries.
	Environments []*appspec.AppSpec
}

// Resolve builds the AppSpecs used to initialize a new AppModel application.
// devModeProps 决定开发模式的路径；不支持开发模式的技术栈（如 blank）会跳过该 section。
func Resolve(
	ctx context.Context,
	db *mongo.Database,
	workspaceID, appID string,
	devModeProps devmode.Props,
) (*ResolvedAppSpec, error) {
	rules, err := store.Of(db, RuleMeta).List(ctx, ByWorkspace(workspaceID))
	if err != nil {
		return nil, errors.Wrap(err, "list workspace application defaults")
	}
	environments, err := store.Of(db, envmodel.EnvMeta).
		List(ctx, envmodel.StdEnvsIn(workspaceID), envmodel.NewestFirst())
	if err != nil {
		return nil, errors.Wrap(err, "list standard environments")
	}

	defaultSpec := newPlatformDefaultSpec(appID)
	// Environment specs contain only sections configured for that environment
	// type. Environments without a matching rule need no initial AppSpec.
	var envSpecs []*appspec.AppSpec
	for _, env := range environments {
		if spec := resolveEnvSpecForRules(appID, env.Name, rules, env.Type, devModeProps); spec != nil {
			envSpecs = append(envSpecs, spec)
		}
	}

	return &ResolvedAppSpec{Default: defaultSpec, Environments: envSpecs}, nil
}

// ResolveForEnv resolves the initial environment-level AppSpec for one
// environment from the workspace's current application default rules, matching
// by env.Type.
//
// Returns nil when no rule matches the environment type, meaning the caller
// has nothing to persist. devMode paths come from the application's capability
// declaration, which is only resolved when a devMode rule matches.
//
// 涉及集合：workspace_app_spec_rules
func ResolveForEnv(
	ctx context.Context,
	db *mongo.Database,
	app *bkmsapp.Application,
	env *envmodel.Environment,
) (*appspec.AppSpec, error) {
	rules, err := store.Of(db, RuleMeta).List(ctx, ByWorkspace(env.WorkspaceID))
	if err != nil {
		return nil, errors.Wrap(err, "list workspace application defaults")
	}
	// devMode 规则只带 enabled；路径来自能力声明，仅在命中时解析技术栈。
	props := devmode.Props{}
	if hasDevModeRuleFor(rules, env.Type) {
		props = mods.Of(app).DevMode.Props
	}
	return resolveEnvSpecForRules(env.OwnerAppID, env.Name, rules, env.Type, props), nil
}

// hasDevModeRuleFor reports whether any devMode rule matches the environment
// type. Kept in one place so the pre-scan and applyTo never drift.
func hasDevModeRuleFor(rules []Rule, envType string) bool {
	for _, rule := range rules {
		if rule.ConfigType == appspec.AppSpecSectionDevMode && lo.Contains(rule.EnvTypes, envType) {
			return true
		}
	}
	return false
}

// resolveEnvSpecForRules applies the rules matching envType to a new AppSpec
// and fills in the devMode paths. Returns nil when the environment type
// matches no rule, meaning no environment-level AppSpec is needed.
func resolveEnvSpecForRules(
	appID, envName string,
	rules []Rule,
	envType string,
	devModeProps devmode.Props,
) *appspec.AppSpec {
	spec := &appspec.AppSpec{AppID: appID, EnvName: envName}
	for _, rule := range rules {
		if lo.Contains(rule.EnvTypes, envType) {
			rule.applyTo(spec)
		}
	}
	if spec.DevMode != nil {
		// devMode 规则只带 enabled；路径来自能力声明。
		// applyTo 与规则共享 section 指针，先复制再改路径。
		if devModeProps.ScriptSet == "" {
			spec.DevMode = nil
		} else {
			devMode := *spec.DevMode
			devMode.SetPaths(devModeProps.WorkPath, devModeProps.MountPath)
			spec.DevMode = &devMode
		}
	}
	if !spec.HasConfiguredSections() {
		return nil
	}
	return spec
}
