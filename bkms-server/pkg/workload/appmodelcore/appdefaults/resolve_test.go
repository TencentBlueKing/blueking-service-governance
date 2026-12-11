package appdefaults_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/capability/devmode"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmsworkspace "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

var _ = Describe("Application default resolution", func() {
	var ctx context.Context
	var diApp *fxtest.App
	var ruleStore *appdefaults.RuleStore
	var db *mongo.Database
	var envService *bkmsenv.EnvService
	var workspaceStore *bkmsworkspace.WorkspaceStore
	var workspace *bkmsworkspace.Workspace

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		bkmsworkspace.ResetLifecycleHooksForTest()
		bkmsenv.ResetHooksForTest()

		diApp = fxtest.New(
			GinkgoT(),
			bkmsenv.FxModule,
			fx.Populate(&envService),
		)
		diApp.RequireStart()
		workspaceStore = testutil.NewStore(GinkgoT(), bkmsworkspace.Meta)
		db = testutil.NewDB(GinkgoT())
		ruleStore = store.Of(db, appdefaults.RuleMeta)
		workspace = dbfactory.Workspace(ctx, workspaceStore)
	})

	AfterEach(func() {
		// Clear documents without Drop so migration-managed unique indexes survive.
		Expect(testutil.CleanupMetaColl(appdefaults.RuleMeta)).To(Succeed())
		Expect(testutil.CleanupCollection("environments")).To(Succeed())
		Expect(bkmsworkspace.Delete(ctx, workspaceStore, workspace.ID)).To(Succeed())
		bkmsworkspace.ResetLifecycleHooksForTest()
		bkmsenv.ResetHooksForTest()
		diApp.RequireStop()
	})

	It("uses platform defaults without persisting rules", func() {
		resolved, err := appdefaults.Resolve(ctx, db, workspace.ID, "app-without-rules", trpcProps())
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Default.AppID).To(Equal("app-without-rules"))
		Expect(resolved.Default.EnvName).To(Equal(appspec.DefaultEnvName))
		Expect(*resolved.Default.Resources.Replicas).To(Equal(int32(1)))
		Expect(*resolved.Default.UpdateStrategy.MaxUnavailable).To(Equal("25%"))
		Expect(resolved.Environments).To(BeEmpty())

		persisted, err := ruleStore.List(ctx, appdefaults.ByWorkspace(workspace.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(persisted).To(BeEmpty())
	})

	It("combines independent section rules for an environment", func() {
		production := dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "production",
		})
		Expect(ruleStore.Create(ctx, resourcesRule(workspace.ID, "production"))).To(Succeed())
		Expect(ruleStore.Create(ctx, devModeRule(workspace.ID, "production", true))).To(Succeed())
		Expect(ruleStore.Create(ctx, tkeRouteEniRule(workspace.ID, true, "production"))).To(Succeed())

		resolved, err := appdefaults.Resolve(ctx, db, workspace.ID, "app-combined-defaults", trpcProps())
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Environments).To(HaveLen(1))
		spec := resolved.Environments[0]
		Expect(spec.AppID).To(Equal("app-combined-defaults"))
		Expect(spec.EnvName).To(Equal(production.Name))
		Expect(*spec.Resources.Replicas).To(Equal(int32(2)))
		Expect(*spec.DevMode.Enabled).To(BeTrue())
		Expect(*spec.TkeRouteEni.Enabled).To(BeTrue())
	})

	It("applies rules to every environment with the matching type", func() {
		productionA := dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "production",
		})
		productionB := dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "production",
		})
		_ = dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "development",
		})
		Expect(ruleStore.Create(ctx, devModeRule(workspace.ID, "production", true))).To(Succeed())

		resolved, err := appdefaults.Resolve(ctx, db, workspace.ID, "app-matching-envs", trpcProps())
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Environments).To(HaveLen(2))

		specs := make(map[string]*appspec.AppSpec, len(resolved.Environments))
		for _, spec := range resolved.Environments {
			specs[spec.EnvName] = spec
		}
		Expect(specs).To(HaveKey(productionA.Name))
		Expect(specs).To(HaveKey(productionB.Name))
		Expect(*specs[productionA.Name].DevMode.Enabled).To(BeTrue())
		Expect(*specs[productionB.Name].DevMode.Enabled).To(BeTrue())
	})

	It("derives devMode paths from the app type", func() {
		development := dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "development",
		})
		Expect(ruleStore.Create(ctx, devModeRule(workspace.ID, "development", true))).To(Succeed())

		resolved, err := appdefaults.Resolve(ctx, db, workspace.ID, "app-taf-dev-mode", tafProps())
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Environments).To(HaveLen(1))
		spec := resolved.Environments[0]
		Expect(spec.EnvName).To(Equal(development.Name))
		Expect(*spec.DevMode.Enabled).To(BeTrue())
		Expect(*spec.DevMode.WorkPath).To(Equal(devmode.TafWorkPath))
		Expect(*spec.DevMode.MountPath).To(Equal(devmode.TafMountPath))

		rules, err := ruleStore.List(ctx, appdefaults.ByWorkspace(workspace.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(rules).To(HaveLen(1))
		Expect(rules[0].Spec.DevMode.WorkPath).To(BeNil())
	})

	It("applies one rule to every environment type it lists", func() {
		production := dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "production",
		})
		staging := dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "staging",
		})
		_ = dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "development",
		})
		Expect(ruleStore.Create(ctx, resourcesRule(workspace.ID, "production", "staging"))).To(Succeed())

		resolved, err := appdefaults.Resolve(ctx, db, workspace.ID, "app-multi-env-types", trpcProps())
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Environments).To(HaveLen(2))

		specs := make(map[string]*appspec.AppSpec, len(resolved.Environments))
		for _, spec := range resolved.Environments {
			specs[spec.EnvName] = spec
		}
		Expect(specs).To(HaveKey(production.Name))
		Expect(specs).To(HaveKey(staging.Name))
		Expect(*specs[production.Name].Resources.Replicas).To(Equal(int32(2)))
		Expect(*specs[staging.Name].Resources.Replicas).To(Equal(int32(2)))
	})

	It("keeps tkeRouteEni when resolving for stacks without devMode capability", func() {
		development := dbfactory.EnvWithOpts(ctx, envService, &dbfactory.EnvOpts{
			WorkspaceID: workspace.ID,
			Type:        "development",
		})
		Expect(ruleStore.Create(ctx, devModeRule(workspace.ID, "development", true))).To(Succeed())
		Expect(ruleStore.Create(ctx, tkeRouteEniRule(workspace.ID, true, "development"))).To(Succeed())

		resolved, err := appdefaults.Resolve(ctx, db, workspace.ID, "app-blank-vpc", devmode.Props{})
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Environments).To(HaveLen(1))
		spec := resolved.Environments[0]
		Expect(spec.EnvName).To(Equal(development.Name))
		Expect(spec.DevMode).To(BeNil())
		Expect(spec.TkeRouteEni).NotTo(BeNil())
		Expect(*spec.TkeRouteEni.Enabled).To(BeTrue())
	})

	It("ResolveForEnv applies resources rules for the environment type", func() {
		Expect(ruleStore.Create(ctx, resourcesRule(workspace.ID, "production"))).To(Succeed())
		app := resolveForEnvApp("app-resolve-one", bkmsapp.AppTypeTRPC)
		env := resolveForEnvEnv(workspace.ID, app.ID, "feat-app-1", "production")

		spec, err := appdefaults.ResolveForEnv(ctx, db, app, env)
		Expect(err).NotTo(HaveOccurred())
		Expect(spec).NotTo(BeNil())
		Expect(spec.AppID).To(Equal("app-resolve-one"))
		Expect(spec.EnvName).To(Equal("feat-app-1"))
		Expect(*spec.Resources.Replicas).To(Equal(int32(2)))
		Expect(*spec.Resources.CPURequests).To(Equal("500m"))
		Expect(*spec.Resources.CPULimits).To(Equal("1"))
		Expect(*spec.Resources.MemoryRequests).To(Equal("1Gi"))
		Expect(*spec.Resources.MemoryLimits).To(Equal("2Gi"))
	})

	It("ResolveForEnv derives devMode paths without polluting the rule", func() {
		Expect(ruleStore.Create(ctx, devModeRule(workspace.ID, "development", true))).To(Succeed())
		app := resolveForEnvApp("app-resolve-dev-mode", bkmsapp.AppTypeTRPC)
		env := resolveForEnvEnv(workspace.ID, app.ID, "feat-app-2", "development")

		spec, err := appdefaults.ResolveForEnv(ctx, db, app, env)
		Expect(err).NotTo(HaveOccurred())
		Expect(spec).NotTo(BeNil())
		Expect(*spec.DevMode.Enabled).To(BeTrue())
		Expect(*spec.DevMode.WorkPath).To(Equal(devmode.TrpcWorkPath))
		Expect(*spec.DevMode.MountPath).To(Equal(devmode.TrpcMountPath))

		rules, err := ruleStore.List(ctx, appdefaults.ByWorkspace(workspace.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(rules).To(HaveLen(1))
		Expect(rules[0].Spec.DevMode.WorkPath).To(BeNil())
	})

	It("ResolveForEnv drops devMode for stacks without a script set", func() {
		Expect(ruleStore.Create(ctx, devModeRule(workspace.ID, "development", true))).To(Succeed())
		// 空技术栈应用没有开发模式能力，命中 devMode 规则时该 section 会被丢弃。
		app := resolveForEnvApp("app-resolve-blank", "")
		env := resolveForEnvEnv(workspace.ID, app.ID, "feat-app-3", "development")

		spec, err := appdefaults.ResolveForEnv(ctx, db, app, env)
		Expect(err).NotTo(HaveOccurred())
		Expect(spec).To(BeNil())
	})

	It("ResolveForEnv returns nil when no rule matches the environment type", func() {
		Expect(ruleStore.Create(ctx, resourcesRule(workspace.ID, "production"))).To(Succeed())
		app := resolveForEnvApp("app-resolve-none", bkmsapp.AppTypeTRPC)
		env := resolveForEnvEnv(workspace.ID, app.ID, "feat-app-4", "test")

		spec, err := appdefaults.ResolveForEnv(ctx, db, app, env)
		Expect(err).NotTo(HaveOccurred())
		Expect(spec).To(BeNil())
	})

	It("ResolveForEnv returns nil without any rules", func() {
		app := resolveForEnvApp("app-resolve-empty", bkmsapp.AppTypeTRPC)
		env := resolveForEnvEnv(workspace.ID, app.ID, "feat-app-5", "test")

		spec, err := appdefaults.ResolveForEnv(ctx, db, app, env)
		Expect(err).NotTo(HaveOccurred())
		Expect(spec).To(BeNil())
	})

	It("ResolveForEnv combines independent section rules for the environment type", func() {
		Expect(ruleStore.Create(ctx, resourcesRule(workspace.ID, "staging"))).To(Succeed())
		Expect(ruleStore.Create(ctx, devModeRule(workspace.ID, "staging", true))).To(Succeed())
		Expect(ruleStore.Create(ctx, tkeRouteEniRule(workspace.ID, true, "staging"))).To(Succeed())
		app := resolveForEnvApp("app-resolve-combined", bkmsapp.AppTypeTAF)
		env := resolveForEnvEnv(workspace.ID, app.ID, "feat-app-6", "staging")

		spec, err := appdefaults.ResolveForEnv(ctx, db, app, env)
		Expect(err).NotTo(HaveOccurred())
		Expect(spec).NotTo(BeNil())
		Expect(*spec.Resources.Replicas).To(Equal(int32(2)))
		Expect(*spec.DevMode.Enabled).To(BeTrue())
		Expect(*spec.DevMode.WorkPath).To(Equal(devmode.TafWorkPath))
		Expect(*spec.DevMode.MountPath).To(Equal(devmode.TafMountPath))
		Expect(*spec.TkeRouteEni.Enabled).To(BeTrue())
	})

	It("ResolveForEnv keeps tkeRouteEni for stacks without devMode capability", func() {
		Expect(ruleStore.Create(ctx, devModeRule(workspace.ID, "development", true))).To(Succeed())
		Expect(ruleStore.Create(ctx, tkeRouteEniRule(workspace.ID, false, "development"))).To(Succeed())
		app := resolveForEnvApp("app-resolve-blank-vpc", "")
		env := resolveForEnvEnv(workspace.ID, app.ID, "feat-app-7", "development")

		spec, err := appdefaults.ResolveForEnv(ctx, db, app, env)
		Expect(err).NotTo(HaveOccurred())
		Expect(spec).NotTo(BeNil())
		Expect(spec.DevMode).To(BeNil())
		Expect(spec.TkeRouteEni).NotTo(BeNil())
		Expect(*spec.TkeRouteEni.Enabled).To(BeFalse())
	})
})

func resolveForEnvApp(appID, appType string) *bkmsapp.Application {
	return &bkmsapp.Application{ID: appID, Type: appType}
}

func resolveForEnvEnv(workspaceID, ownerAppID, name, envType string) *envmodel.Environment {
	return &envmodel.Environment{
		Name:        name,
		Type:        envType,
		WorkspaceID: workspaceID,
		OwnerAppID:  ownerAppID,
	}
}

func resourcesRule(workspaceID string, envTypes ...string) *appdefaults.Rule {
	return &appdefaults.Rule{
		WorkspaceID: workspaceID,
		ConfigType:  appspec.AppSpecSectionResources,
		EnvTypes:    envTypes,
		Spec: &appspec.AppSpec{
			Resources: resourcesSpec(2, "500m", "1", "1Gi", "2Gi"),
		},
	}
}

func devModeRule(workspaceID, envType string, enabled bool) *appdefaults.Rule {
	return &appdefaults.Rule{
		WorkspaceID: workspaceID,
		ConfigType:  appspec.AppSpecSectionDevMode,
		EnvTypes:    []string{envType},
		Spec: &appspec.AppSpec{
			DevMode: &appspec.DevModeSpec{Enabled: lo.ToPtr(enabled)},
		},
	}
}

func tkeRouteEniRule(workspaceID string, enabled bool, envTypes ...string) *appdefaults.Rule {
	return &appdefaults.Rule{
		WorkspaceID: workspaceID,
		ConfigType:  appspec.AppSpecSectionTkeRouteEni,
		EnvTypes:    envTypes,
		Spec: &appspec.AppSpec{
			TkeRouteEni: &appspec.TkeRouteEniSpec{Enabled: lo.ToPtr(enabled)},
		},
	}
}

// trpcProps 返回 tRPC 技术栈的开发模式能力参数。
func trpcProps() devmode.Props {
	return devmode.Props{
		ScriptSet: devmode.ScriptSetTRPC,
		WorkPath:  devmode.TrpcWorkPath,
		MountPath: devmode.TrpcMountPath,
	}
}

// tafProps 返回 TAF 技术栈的开发模式能力参数。
func tafProps() devmode.Props {
	return devmode.Props{
		ScriptSet: devmode.ScriptSetTAF,
		WorkPath:  devmode.TafWorkPath,
		MountPath: devmode.TafMountPath,
	}
}
