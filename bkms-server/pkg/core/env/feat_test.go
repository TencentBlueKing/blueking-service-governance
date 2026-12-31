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

package env_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/resname"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/trafficmanager"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
	appspechooks "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec/hooks"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
	envvarhooks "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars/hooks"
	envvartypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars/types"
)

var _ = Describe("FeatureEnvService", func() {
	var (
		ctx           context.Context
		appStore      *bkmsapp.ApplicationStore
		envSvc        *bkmsenv.EnvService
		envStore      *model.EnvironmentStore
		db            *mongo.Database
		service       *bkmsenv.FeatureEnvService
		nsInitializer *MockFeatureEnvNamespaceInitializer
		diApp         *fxtest.App
	)

	BeforeEach(func() {
		bkmsenv.ResetHooksForTest()
		nsInitializer = NewMockFeatureEnvNamespaceInitializer(GinkgoT())
		appStore = testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
		envStore = testutil.NewStore(GinkgoT(), model.EnvMeta)
		diApp = fxtest.New(
			GinkgoT(),
			bkmsenv.FxModule,
			envvars.FxModule,
			appdefaults.FxModule,
			bkmonitor.FxModule,
			fxtest.WithTestLogger(GinkgoT()),
			fx.Replace(fx.Annotate(
				nsInitializer,
				fx.As(new(bkmsenv.FeatureEnvNamespaceInitializer)),
			)),
			fx.Populate(&envSvc, &service),
		)
		diApp.RequireStart()
		db = testutil.NewDB(GinkgoT())

		ctx = testutil.NewDefaultTenantContext()
		envvarhooks.RegisterDeleteHooks(db)
	})

	AfterEach(func() {
		bkmsenv.ResetHooksForTest()
		Expect(testutil.CleanupCollection("environments")).To(Succeed())
		Expect(testutil.CleanupCollection(model.FeatureEnvCounterCollection)).To(Succeed())
		Expect(testutil.CleanupMetaColl(envvars.ScopedEnvVarMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(appdefaults.RuleMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(appspec.AppSpecMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(bkmonitor.ApmInstConfigMeta)).To(Succeed())
		diApp.RequireStop()
	})

	It("lists app feature environments together with available source environments", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		deletedSourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		firstFeatureEnv := dbfactory.FeatEnv(ctx, envSvc, app, sourceEnv)
		secondFeatureEnv := dbfactory.FeatEnv(ctx, envSvc, app, deletedSourceEnv)

		otherApp := dbfactory.Application(ctx, appStore)
		otherSourceEnv := dbfactory.Env(ctx, envSvc, otherApp.WorkspaceID)
		_ = dbfactory.FeatEnv(ctx, envSvc, otherApp, otherSourceEnv)

		Expect(envStore.DeleteIfExists(ctx, store.ByID(deletedSourceEnv.ID))).To(Succeed())

		featureEnvs, sourceEnvByFeatEnvName, err := bkmsenv.ListAppFeatEnvs(ctx, db, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(featureEnvs).To(HaveLen(2))
		Expect([]string{featureEnvs[0].Name, featureEnvs[1].Name}).To(ConsistOf(
			firstFeatureEnv.Name,
			secondFeatureEnv.Name,
		))
		Expect(sourceEnvByFeatEnvName).To(HaveLen(1))
		Expect(sourceEnvByFeatEnvName).To(HaveKey(firstFeatureEnv.Name))
		Expect(sourceEnvByFeatEnvName[firstFeatureEnv.Name].ID).To(Equal(sourceEnv.ID))
		Expect(sourceEnvByFeatEnvName).NotTo(HaveKey(secondFeatureEnv.Name))
	})

	It("initializes the feature environment AppSpec from matching workspace rules", func() {
		app := dbfactory.ApplicationWithOpts(
			ctx,
			appStore,
			&dbfactory.ApplicationOpts{Type: bkmsapp.AppTypeBKMSApp, Framework: "trpc", Language: "go"},
		)
		sourceEnv := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
			WorkspaceID: app.WorkspaceID,
			Type:        "development",
		})
		ruleStore := store.Of(db, appdefaults.RuleMeta)
		dbfactory.ResourcesRule(ctx, ruleStore, app.WorkspaceID, "development")
		dbfactory.DevModeRule(ctx, ruleStore, app.WorkspaceID, "development", true)
		dbfactory.TkeRouteEniRule(ctx, ruleStore, app.WorkspaceID, true, "development")
		namespace := fmt.Sprintf("feat-%s-1", app.ID)
		nsInitializer.EXPECT().Initialize(
			ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, namespace, expectedOwnerLabels(app, namespace),
		).Return(nil).Once()

		featEnv, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "appspec init",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(err).NotTo(HaveOccurred())

		spec, err := store.Of(db, appspec.AppSpecMeta).Get(ctx, appspec.ByAppEnv(app.ID, featEnv.Name))
		Expect(err).NotTo(HaveOccurred())
		Expect(*spec.Resources.Replicas).To(Equal(int32(2)))
		Expect(*spec.Resources.CPURequests).To(Equal("500m"))
		Expect(*spec.Resources.CPULimits).To(Equal("1"))
		Expect(*spec.Resources.MemoryRequests).To(Equal("1Gi"))
		Expect(*spec.Resources.MemoryLimits).To(Equal("2Gi"))
		Expect(*spec.DevMode.Enabled).To(BeTrue())
		Expect(*spec.TkeRouteEni.Enabled).To(BeTrue())
	})

	It("writes no AppSpec for a feature environment without matching rules", func() {
		app := dbfactory.ApplicationWithOpts(
			ctx,
			appStore,
			&dbfactory.ApplicationOpts{Type: bkmsapp.AppTypeBKMSApp, Framework: "trpc", Language: "go"},
		)
		sourceEnv := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
			WorkspaceID: app.WorkspaceID,
			Type:        "development",
		})
		namespace := fmt.Sprintf("feat-%s-1", app.ID)
		nsInitializer.EXPECT().Initialize(
			ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, namespace, expectedOwnerLabels(app, namespace),
		).Return(nil).Once()

		featEnv, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "no matching rules",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(err).NotTo(HaveOccurred())

		_, err = store.Of(db, appspec.AppSpecMeta).Get(ctx, appspec.ByAppEnv(app.ID, featEnv.Name))
		Expect(errors.Is(err, appspec.ErrAppSpecNotFound)).To(BeTrue())
	})

	It("cleans up the environment when AppSpec initialization fails", func() {
		app := dbfactory.ApplicationWithOpts(
			ctx,
			appStore,
			&dbfactory.ApplicationOpts{Type: bkmsapp.AppTypeBKMSApp, Framework: "trpc", Language: "go"},
		)
		sourceEnv := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
			WorkspaceID: app.WorkspaceID,
			Type:        "development",
		})
		appspechooks.RegisterDeleteHooks(db)

		failingInitializer := NewMockFeatureEnvAppSpecInitializer(GinkgoT())
		failingInitializer.EXPECT().Initialize(mock.Anything, mock.Anything, mock.Anything).
			Return(errors.New("boom")).Once()
		var failingSvc *bkmsenv.FeatureEnvService
		failingApp := fxtest.New(
			GinkgoT(),
			bkmsenv.FxModule,
			envvars.FxModule,
			appdefaults.FxModule,
			bkmonitor.FxModule,
			fxtest.WithTestLogger(GinkgoT()),
			fx.Replace(fx.Annotate(
				nsInitializer,
				fx.As(new(bkmsenv.FeatureEnvNamespaceInitializer)),
			)),
			fx.Replace(fx.Annotate(
				failingInitializer,
				fx.As(new(bkmsenv.FeatureEnvAppSpecInitializer)),
			)),
			fx.Populate(&failingSvc),
		)
		failingApp.RequireStart()
		defer failingApp.RequireStop()

		_, err := failingSvc.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "init fails",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(err).To(HaveOccurred())

		featEnvs, err := store.Of(db, model.EnvMeta).List(ctx, model.FeatEnvsOf(app.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(featEnvs).To(BeEmpty())
	})

	It("registers the AppSpec cleanup hook for environment deletion", func() {
		Expect(bkmsenv.IsDeleteHookRegistered(appspechooks.CleanupEnvSpecHookName)).To(BeFalse())
		appspechooks.RegisterDeleteHooks(db)
		Expect(bkmsenv.IsDeleteHookRegistered(appspechooks.CleanupEnvSpecHookName)).To(BeTrue())
	})

	It("creates feature environments from a visible standard source environment", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		app.VisibleEnvNames = []string{sourceEnv.Name}
		_, err := envvars.CreateSimpleEnvScopeVar(ctx, db, *sourceEnv, "SOURCE_ONLY", "source-value", "")
		Expect(err).NotTo(HaveOccurred())
		sourceEnv.Cluster.IsFederation = true
		firstNamespace := fmt.Sprintf("feat-%s-1", app.ID)
		nsInitializer.EXPECT().Initialize(
			ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, firstNamespace, expectedOwnerLabels(app, firstNamespace),
		).
			Return(nil).Once()

		featEnv, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "  登录联调  ",
			Creator:     "alice",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(err).NotTo(HaveOccurred())

		// Create the first feat env and check
		expectedEnv := deriveFeatureEnv(sourceEnv, model.Environment{
			ID:          featEnv.ID,
			Name:        firstNamespace,
			DisplayName: "登录联调",
			OwnerAppID:  app.ID,
			Creator:     "alice",
		})
		expectEnvironmentsEqual(featEnv, expectedEnv)

		storedEnv, err := envStore.GetByID(ctx, featEnv.ID)
		Expect(err).NotTo(HaveOccurred())
		expectEnvironmentsEqual(storedEnv, expectedEnv)
		firstVars, err := envvars.List(
			ctx, db,
			app.WorkspaceID,
			envvars.WithScopes(envvartypes.ScopeEnv(featEnv.Name)),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(firstVars).To(BeEmpty())

		// Create another feat env and check
		secondNamespace := fmt.Sprintf("feat-%s-2", app.ID)
		nsInitializer.EXPECT().Initialize(
			ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, secondNamespace, expectedOwnerLabels(app, secondNamespace),
		).
			Return(nil).Once()
		nextEnv, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "第二个",
			Creator:     "alice",
			CopyEnvVars: false,
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(err).NotTo(HaveOccurred())
		secondVars, err := envvars.List(
			ctx, db,
			app.WorkspaceID,
			envvars.WithScopes(envvartypes.ScopeEnv(nextEnv.Name)),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(secondVars).To(BeEmpty())
		expectEnvironmentsEqual(nextEnv, deriveFeatureEnv(sourceEnv, model.Environment{
			ID:          nextEnv.ID,
			Name:        secondNamespace,
			DisplayName: "第二个",
			OwnerAppID:  app.ID,
			Creator:     "alice",
		}))
	})

	Describe("APM binding", func() {
		var (
			app       *bkmsapp.Application
			sourceEnv *model.Environment
			namespace string
		)

		bindSourceApm := func() {
			apm := &bkmonitor.ApmInstConfig{
				WorkspaceID: app.WorkspaceID, ApmID: 1001, Name: sourceEnv.Name, Token: "source-token", Creator: "alice",
			}
			Expect(store.Of(db, bkmonitor.ApmInstConfigMeta).Create(ctx, apm)).To(Succeed())
			Expect(bkmonitor.NewApmService(db).BindToEnv(ctx, apm, sourceEnv.ID, sourceEnv.Name)).To(Succeed())
		}
		boundEnvNames := func() []string {
			apm, err := store.Of(db, bkmonitor.ApmInstConfigMeta).Get(ctx, bkmonitor.ApmByApmID(1001))
			Expect(err).NotTo(HaveOccurred())
			return lo.Map(apm.AssociatedEnvs, func(e bkmonitor.EnvInfo, _ int) string { return e.EnvName })
		}
		builtinValues := func(envName string) map[string]string {
			vars, err := envvars.List(ctx, db, app.WorkspaceID,
				envvars.WithScopes(envvartypes.ScopeEnv(envName)), envvars.WithOnlyBuiltin())
			Expect(err).NotTo(HaveOccurred())
			return lo.SliceToMap(vars, func(v envvars.ScopedEnvVar) (string, string) { return v.Key, v.Value })
		}
		create := func(svc *bkmsenv.FeatureEnvService, mode bkmsenv.ApmBindMode) (*model.Environment, error) {
			return svc.Create(ctx, bkmsenv.CreateFeatureEnvInput{
				App: app, SourceEnv: sourceEnv, DisplayName: "apm", ApmBindMode: mode,
				NsType: bkmsenv.NsTypeIndependent,
			})
		}
		expectNamespaceInit := func(err error) {
			nsInitializer.EXPECT().Initialize(
				ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, namespace, expectedOwnerLabels(app, namespace),
			).Return(err).Once()
		}

		BeforeEach(func() {
			oldGRPC, oldHTTP := config.G.BkMonitor.AppAPMEndpoint, config.G.BkMonitor.AppAPMHttpEndpoint
			config.G.BkMonitor.AppAPMEndpoint = "apm.example.com:4317"
			config.G.BkMonitor.AppAPMHttpEndpoint = "http://apm.example.com:4318"
			DeferCleanup(func() {
				config.G.BkMonitor.AppAPMEndpoint, config.G.BkMonitor.AppAPMHttpEndpoint = oldGRPC, oldHTTP
			})

			app = dbfactory.Application(ctx, appStore)
			sourceEnv = dbfactory.Env(ctx, envSvc, app.WorkspaceID)
			namespace = fmt.Sprintf("feat-%s-1", app.ID)
		})

		DescribeTable("inherits the APM of the source environment by default",
			func(mode bkmsenv.ApmBindMode) {
				bindSourceApm()
				expectNamespaceInit(nil)

				featEnv, err := create(service, mode)
				Expect(err).NotTo(HaveOccurred())
				Expect(boundEnvNames()).To(ConsistOf(sourceEnv.Name, featEnv.Name))
				Expect(builtinValues(featEnv.Name)).To(Equal(map[string]string{
					bkmsenv.EnvVarNameApmGRPCAPI: "apm.example.com:4317",
					bkmsenv.EnvVarNameApmHTTPAPI: "http://apm.example.com:4318",
					bkmsenv.EnvVarNameApmToken:   "source-token",
				}))
			},
			Entry("unset", bkmsenv.ApmBindMode("")),
			Entry("source", bkmsenv.ApmBindModeSource),
		)

		It("does not bind any APM when the mode is none", func() {
			bindSourceApm()
			expectNamespaceInit(nil)

			featEnv, err := create(service, bkmsenv.ApmBindModeNone)
			Expect(err).NotTo(HaveOccurred())
			Expect(boundEnvNames()).To(ConsistOf(sourceEnv.Name))
			Expect(builtinValues(featEnv.Name)).To(BeEmpty())
		})

		It("still creates the environment when the source environment has no APM", func() {
			expectNamespaceInit(nil)

			featEnv, err := create(service, bkmsenv.ApmBindModeSource)
			Expect(err).NotTo(HaveOccurred())
			_, err = store.Of(db, bkmonitor.ApmInstConfigMeta).Get(ctx, bkmonitor.ApmBoundToEnv(featEnv.ID))
			Expect(errors.Is(err, bkmonitor.ErrApmInstConfigNotFound)).To(BeTrue())
			Expect(builtinValues(featEnv.Name)).To(BeEmpty())
		})

		It("removes the binding and variables when namespace creation fails", func() {
			bindSourceApm()
			initErr := errors.New("namespace initialization failed")
			expectNamespaceInit(initErr)

			_, err := create(service, bkmsenv.ApmBindModeSource)
			Expect(err).To(MatchError(initErr))
			Expect(boundEnvNames()).To(ConsistOf(sourceEnv.Name))
			Expect(builtinValues(namespace)).To(BeEmpty())
			_, err = envStore.Get(ctx, model.ByName(app.WorkspaceID, namespace))
			Expect(err).To(MatchError(model.ErrEnvNotFound))
		})

		It("removes the environment when binding fails", func() {
			bindErr := errors.New("bind failed")
			binder := NewMockFeatureEnvApmBinder(GinkgoT())
			binder.EXPECT().InheritApm(mock.Anything, mock.Anything, mock.Anything).Return(bindErr).Once()
			binder.EXPECT().UnbindApm(mock.Anything, mock.Anything).Return(nil).Once()
			failingSvc := bkmsenv.NewFeatureEnvService(
				db,
				envvars.NewFeatureEnvVarCopier(db),
				appdefaults.NewFeatureEnvAppSpecInitializer(db),
				binder,
				nsInitializer,
			)

			_, err := create(failingSvc, bkmsenv.ApmBindModeSource)
			Expect(err).To(MatchError(bindErr))
			_, err = envStore.Get(ctx, model.ByName(app.WorkspaceID, namespace))
			Expect(err).To(MatchError(model.ErrEnvNotFound))
		})

		It("rejects an unknown bind mode", func() {
			_, err := create(service, "other")
			Expect(err).To(MatchError(bkmsenv.ErrInvalidFeatureEnvInput))
		})
	})

	It("copies custom variables as an independent snapshot including sensitive values", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		plainID, err := envvars.CreateSimpleEnvScopeVar(
			ctx, db,
			*sourceEnv,
			"CONFIG_KEY",
			"source-value",
			"config desc",
		)
		Expect(err).NotTo(HaveOccurred())
		secret := &envvars.ScopedEnvVar{
			WorkspaceID: app.WorkspaceID, ScopeType: envvartypes.ScopeTypeEnv, ScopeValue: sourceEnv.Name,
			Key: "SECRET", Value: "source-secret", Description: "secret desc", IsSensitive: true,
		}
		Expect(store.Of(db, envvars.ScopedEnvVarMeta).Create(ctx, secret)).To(Succeed())
		secretID := secret.ID
		for _, variable := range []envvars.ScopedEnvVar{
			{ScopeType: envvartypes.ScopeTypeWorkspace, Key: "PUBLIC", Value: "public"},
			{ScopeType: envvartypes.ScopeTypeEnvType, ScopeValue: sourceEnv.Type, Key: "TYPE_VAR", Value: "type"},
			{ScopeType: envvartypes.ScopeTypeEnv, ScopeValue: sourceEnv.Name, Key: "BUILTIN", Value: "builtin", IsBuiltin: true},
		} {
			variable.WorkspaceID = app.WorkspaceID
			err = store.Of(db, envvars.ScopedEnvVarMeta).Create(ctx, &variable)
			Expect(err).NotTo(HaveOccurred())
		}
		namespace := fmt.Sprintf("feat-%s-1", app.ID)
		nsInitializer.EXPECT().Initialize(
			ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, namespace, expectedOwnerLabels(app, namespace),
		).Return(nil).Once()

		featureEnv, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App: app, SourceEnv: sourceEnv, DisplayName: "copy variables", CopyEnvVars: true,
			NsType: bkmsenv.NsTypeIndependent,
		})
		Expect(err).NotTo(HaveOccurred())
		copied, err := envvars.List(
			ctx, db,
			app.WorkspaceID,
			envvars.WithScopes(envvartypes.ScopeEnv(featureEnv.Name)),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(copied).To(HaveLen(2))
		Expect(copied[0].Key).To(Equal("CONFIG_KEY"))
		Expect(copied[0].Value).To(Equal("source-value"))
		Expect(copied[0].Description).To(Equal("config desc"))
		Expect(copied[0].IsSensitive).To(BeFalse())
		Expect(copied[0].ID).NotTo(Equal(plainID))
		Expect(copied[1].Key).To(Equal("SECRET"))
		Expect(copied[1].Value).To(Equal("source-secret"))
		Expect(copied[1].Description).To(Equal("secret desc"))
		Expect(copied[1].IsSensitive).To(BeTrue())
		Expect(copied[1].ID).NotTo(Equal(secretID))

		builtins, err := envvars.List(ctx, db, app.WorkspaceID,
			envvars.WithScopes(envvartypes.ScopeEnv(featureEnv.Name)), envvars.WithOnlyBuiltin())
		Expect(err).NotTo(HaveOccurred())
		Expect(builtins).To(BeEmpty())

		Expect(envvars.UpdateByID(ctx, db, app.WorkspaceID, plainID, envvars.ScopedEnvVarUpdateData{
			Key: "CONFIG_KEY", Value: lo.ToPtr("source-updated"),
		})).To(Succeed())
		featurePlain, err := store.Of(db, envvars.ScopedEnvVarMeta).
			Get(ctx, envvars.ByID(app.WorkspaceID, copied[0].ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(featurePlain.Value).To(Equal("source-value"))
		Expect(envvars.UpdateByID(ctx, db, app.WorkspaceID, copied[1].ID, envvars.ScopedEnvVarUpdateData{
			Key: "SECRET", Value: lo.ToPtr("feature-updated"),
		})).To(Succeed())
		sourceSecret, err := store.Of(db, envvars.ScopedEnvVarMeta).Get(ctx, envvars.ByID(app.WorkspaceID, secretID))
		Expect(err).NotTo(HaveOccurred())
		Expect(sourceSecret.Value).To(Equal("source-secret"))
		Expect(
			store.Of(db, envvars.ScopedEnvVarMeta).Delete(ctx, envvars.ByID(app.WorkspaceID, copied[0].ID)),
		).To(Succeed())
		sourcePlain, err := store.Of(db, envvars.ScopedEnvVarMeta).Get(ctx, envvars.ByID(app.WorkspaceID, plainID))
		Expect(err).NotTo(HaveOccurred())
		Expect(sourcePlain.Value).To(Equal("source-updated"))
	})

	It("cleans the entire target scope through delete hooks before removing a failed environment", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		for _, key := range []string{"A_OK", "Z_FAIL"} {
			_, err := envvars.CreateSimpleEnvScopeVar(ctx, db, *sourceEnv, key, "source", "")
			Expect(err).NotTo(HaveOccurred())
		}
		namespace := fmt.Sprintf("feat-%s-1", app.ID)
		// 目标作用域里先占住第二个 key，复制写完 A_OK 后在 Z_FAIL 上撞唯一索引。
		_, err := envvars.CreateSimpleEnvScopeVar(
			ctx, db,
			model.Environment{WorkspaceID: app.WorkspaceID, Name: namespace},
			"Z_FAIL",
			"pre-existing",
			"",
		)
		Expect(err).NotTo(HaveOccurred())

		_, err = service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App: app, SourceEnv: sourceEnv, DisplayName: "partial copy failure", CopyEnvVars: true,
			NsType: bkmsenv.NsTypeIndependent,
		})
		Expect(err).To(MatchError(envvars.ErrScopedEnvVarKeyConflict))
		_, err = envStore.Get(ctx, model.ByName(app.WorkspaceID, namespace))
		Expect(err).To(MatchError(model.ErrEnvNotFound))
		// 环境即将删除，目标作用域内的本次副本及并发写入记录都必须清理。
		copied, err := envvars.List(ctx, db, app.WorkspaceID, envvars.WithScopes(envvartypes.ScopeEnv(namespace)))
		Expect(err).NotTo(HaveOccurred())
		Expect(copied).To(BeEmpty())
		sourceVars, err := envvars.List(
			ctx, db,
			app.WorkspaceID,
			envvars.WithScopes(envvartypes.ScopeEnv(sourceEnv.Name)),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(sourceVars).To(HaveLen(2))
	})

	It("keeps a failed environment when cleanup fails and allows deletion to be retried", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		err := store.Of(db, envvars.ScopedEnvVarMeta).Create(ctx, &envvars.ScopedEnvVar{
			WorkspaceID: app.WorkspaceID, ScopeType: envvartypes.ScopeTypeEnv, ScopeValue: sourceEnv.Name,
			Key: "A_SECRET", Value: "source-secret", IsSensitive: true,
		})
		Expect(err).NotTo(HaveOccurred())
		_, err = envvars.CreateSimpleEnvScopeVar(ctx, db, *sourceEnv, "Z_FAIL", "source", "")
		Expect(err).NotTo(HaveOccurred())
		namespace := fmt.Sprintf("feat-%s-1", app.ID)
		_, err = envvars.CreateSimpleEnvScopeVar(ctx, db,
			model.Environment{WorkspaceID: app.WorkspaceID, Name: namespace}, "Z_FAIL", "concurrent-value", "")
		Expect(err).NotTo(HaveOccurred())

		bkmsenv.ResetHooksForTest()
		allowCleanup := false
		cleanupErr := errors.New("cleanup failed")
		Expect(bkmsenv.RegisterDeleteHook("test.cleanup_failure", func(context.Context, model.Environment) error {
			if !allowCleanup {
				return cleanupErr
			}
			return nil
		})).To(BeTrue())
		envvarhooks.RegisterDeleteHooks(db)

		_, err = service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App: app, SourceEnv: sourceEnv, DisplayName: "cleanup failure", CopyEnvVars: true,
			NsType: bkmsenv.NsTypeIndependent,
		})
		Expect(err).To(MatchError(ContainSubstring("cleanup failed")))
		Expect(errors.Is(err, cleanupErr)).To(BeTrue())
		Expect(errors.Is(err, envvars.ErrScopedEnvVarKeyConflict)).To(BeFalse())
		Expect(err.Error()).To(ContainSubstring("delete this environment before retrying"))
		Expect(err.Error()).To(ContainSubstring(namespace))
		retainedEnv, getErr := envStore.Get(ctx, model.ByName(app.WorkspaceID, namespace))
		Expect(getErr).NotTo(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring(retainedEnv.ID.Hex()))
		remaining, err := envvars.List(ctx, db, app.WorkspaceID, envvars.WithScopes(envvartypes.ScopeEnv(namespace)))
		Expect(err).NotTo(HaveOccurred())
		Expect(remaining).To(HaveLen(2))
		Expect(remaining[0].Key).To(Equal("A_SECRET"))
		Expect(remaining[0].IsSensitive).To(BeTrue())

		allowCleanup = true
		Expect(envSvc.Delete(ctx, retainedEnv.ID)).To(Succeed())
		_, err = envStore.GetByID(ctx, retainedEnv.ID)
		Expect(err).To(MatchError(model.ErrEnvNotFound))
		remaining, err = envvars.List(ctx, db, app.WorkspaceID, envvars.WithScopes(envvartypes.ScopeEnv(namespace)))
		Expect(err).NotTo(HaveOccurred())
		Expect(remaining).To(BeEmpty())
	})

	It("returns the error and removes the environment when namespace creation fails", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		_, err := envvars.CreateSimpleEnvScopeVar(ctx, db, *sourceEnv, "CONFIG_KEY", "source-value", "")
		Expect(err).NotTo(HaveOccurred())
		namespace := fmt.Sprintf("feat-%s-1", app.ID)
		initErr := errors.New("namespace initialization failed")
		nsInitializer.EXPECT().Initialize(
			ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, namespace, expectedOwnerLabels(app, namespace),
		).Return(initErr).Once()

		featEnv, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "登录联调",
			Creator:     "alice",
			CopyEnvVars: true,
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(featEnv).To(BeNil())
		Expect(errors.Is(err, initErr)).To(BeTrue())
		Expect(err.Error()).To(ContainSubstring(namespace))

		_, err = envStore.Get(ctx, model.AppEnvByName(app.WorkspaceID, app.ID, namespace))
		Expect(err).To(MatchError(model.ErrEnvNotFound))
		copied, err := envvars.List(ctx, db, app.WorkspaceID, envvars.WithScopes(envvartypes.ScopeEnv(namespace)))
		Expect(err).NotTo(HaveOccurred())
		Expect(copied).To(BeEmpty())
		sourceVars, err := envvars.List(
			ctx, db,
			app.WorkspaceID,
			envvars.WithScopes(envvartypes.ScopeEnv(sourceEnv.Name)),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(sourceVars).To(HaveLen(1))
	})

	It("keeps the environment for retried deletion when cleanup after namespace failure fails", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		namespace := fmt.Sprintf("feat-%s-1", app.ID)
		initErr := errors.New("namespace initialization failed")
		nsInitializer.EXPECT().Initialize(
			ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, namespace, expectedOwnerLabels(app, namespace),
		).Return(initErr).Once()

		bkmsenv.ResetHooksForTest()
		allowCleanup := false
		cleanupErr := errors.New("cleanup failed")
		Expect(bkmsenv.RegisterDeleteHook("test.cleanup_failure", func(context.Context, model.Environment) error {
			if !allowCleanup {
				return cleanupErr
			}
			return nil
		})).To(BeTrue())

		_, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App: app, SourceEnv: sourceEnv, DisplayName: "cleanup failure", NsType: bkmsenv.NsTypeIndependent,
		})
		Expect(errors.Is(err, cleanupErr)).To(BeTrue())
		Expect(err.Error()).To(ContainSubstring(initErr.Error()))
		Expect(err.Error()).To(ContainSubstring("delete this environment before retrying"))
		retainedEnv, getErr := envStore.Get(ctx, model.ByName(app.WorkspaceID, namespace))
		Expect(getErr).NotTo(HaveOccurred())

		allowCleanup = true
		Expect(envSvc.Delete(ctx, retainedEnv.ID)).To(Succeed())
		_, err = envStore.GetByID(ctx, retainedEnv.ID)
		Expect(err).To(MatchError(model.ErrEnvNotFound))
	})

	It("returns domain conflict error when creating a feature env with an occupied cluster namespace", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		occupiedNamespace := fmt.Sprintf("feat-%s-1", app.ID)
		occupiedEnvName := "occupied-" + occupiedNamespace
		occupiedWorkspaceID := "other-workspace-" + app.ID
		err := envStore.Create(ctx, &model.Environment{
			Name:        occupiedEnvName,
			DisplayName: occupiedEnvName,
			Type:        sourceEnv.Type,
			WorkspaceID: occupiedWorkspaceID,
			Cluster: model.BizCluster{
				ProjectCode: sourceEnv.Cluster.ProjectCode,
				ClusterID:   sourceEnv.Cluster.ClusterID,
				ClusterType: sourceEnv.Cluster.ClusterType,
				Namespace:   occupiedNamespace,
			},
		})
		Expect(err).NotTo(HaveOccurred())

		_, err = service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "联调",
			Creator:     "alice",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(bkmsenv.IsErrEnvClusterNamespaceOccupied(err)).To(BeTrue())

		occupiedErr, ok := bkmsenv.GetEnvClusterNamespaceConflictInfo(err)
		Expect(ok).To(BeTrue())
		Expect(occupiedErr.ClusterID).To(Equal(sourceEnv.Cluster.ClusterID))
		Expect(occupiedErr.Namespace).To(Equal(occupiedNamespace))
		Expect(occupiedErr.OccupiedByEnvName).To(Equal(occupiedEnvName))
		Expect(occupiedErr.OccupiedByWorkspaceID).To(Equal(occupiedWorkspaceID))
	})

	It("rejects creating a feature environment after its source is hidden", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		visibleEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		Expect(appStore.Update(ctx,
			map[string]any{"visibleEnvNames": []string{visibleEnv.Name}}, bkmsapp.ByID(app.ID),
		)).To(Succeed())
		app, err := appStore.Get(ctx, bkmsapp.ByID(app.ID))
		Expect(err).NotTo(HaveOccurred())

		featureEnv, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "hidden source",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(errors.Is(err, bkmsenv.ErrInvalidFeatureEnvInput)).To(BeTrue())
		Expect(err).To(MatchError(ContainSubstring(sourceEnv.Name)))
		Expect(featureEnv).To(BeNil())

		featureEnvs, err := envStore.List(ctx, model.FeatEnvsOf(app.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(featureEnvs).To(BeEmpty())
	})

	It("rejects feature environments as source environments", func() {
		app := dbfactory.Application(ctx, appStore)
		standardEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		sourceEnv := dbfactory.FeatEnv(ctx, envSvc, app, standardEnv)

		_, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "联调",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(err).To(MatchError(ContainSubstring("SourceEnv must be a standard environment")))
	})

	It("rejects invalid display names and cross-workspace source environments", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, "other-workspace")

		_, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "联调",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(err).To(MatchError(ContainSubstring("SourceEnv must belong to the same workspace as app")))

		sourceEnv.WorkspaceID = app.WorkspaceID
		_, err = service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App:         app,
			SourceEnv:   sourceEnv,
			DisplayName: "   ",
			NsType:      bkmsenv.NsTypeIndependent,
		})
		Expect(err).To(MatchError(ContainSubstring("DisplayName must not be blank")))
	})

	Describe("when clusters are registered in workspace", func() {
		var (
			app       *bkmsapp.Application
			sourceEnv *model.Environment
		)

		BeforeEach(func() {
			origin := config.G.BCS.ClusterTokenSource
			config.G.BCS.ClusterTokenSource = config.ClusterTokenSourceWorkspace
			DeferCleanup(func() { config.G.BCS.ClusterTokenSource = origin })

			app = dbfactory.Application(ctx, appStore)
			sourceEnv = dbfactory.Env(ctx, envSvc, app.WorkspaceID)
			app.VisibleEnvNames = []string{sourceEnv.Name}
		})

		registerSourceCluster := func(isShared bool) {
			wcStore := testutil.NewStore(GinkgoT(), cluster.WorkspaceClusterMeta)
			Expect(wcStore.CreateMany(ctx, []*cluster.WorkspaceCluster{{
				WorkspaceID: app.WorkspaceID,
				ClusterID:   sourceEnv.Cluster.ClusterID,
				IsShared:    isShared,
				TokenID:     "token-id",
			}})).To(Succeed())
		}

		createWithNsType := func(nsType bkmsenv.NsType) (*model.Environment, error) {
			return service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
				App: app, SourceEnv: sourceEnv, DisplayName: "联调", NsType: nsType,
			})
		}

		It("rejects independent namespaces on a shared cluster", func() {
			registerSourceCluster(true)

			_, err := createWithNsType(bkmsenv.NsTypeIndependent)
			Expect(errors.Is(err, bkmsenv.ErrInvalidFeatureEnvInput)).To(BeTrue())
			Expect(err).To(MatchError(ContainSubstring("nsType must be shared")))
		})

		It("allows sharing the source namespace on a shared cluster", func() {
			registerSourceCluster(true)

			featEnv, err := createWithNsType(bkmsenv.NsTypeShared)
			Expect(err).NotTo(HaveOccurred())
			Expect(featEnv.SharesNamespace()).To(BeTrue())
		})

		It("allows independent namespaces on a non-shared cluster", func() {
			registerSourceCluster(false)
			namespace := fmt.Sprintf("feat-%s-1", app.ID)
			nsInitializer.EXPECT().Initialize(
				ctx, app.WorkspaceID, sourceEnv.Cluster.ClusterID, namespace, expectedOwnerLabels(app, namespace),
			).Return(nil).Once()

			_, err := createWithNsType(bkmsenv.NsTypeIndependent)
			Expect(err).NotTo(HaveOccurred())
		})

		It("rejects independent namespaces when the source cluster is not registered", func() {
			_, err := createWithNsType(bkmsenv.NsTypeIndependent)
			Expect(errors.Is(err, cluster.ErrClusterNotRegistered)).To(BeTrue())
			_, err = envStore.Get(ctx, model.ByName(app.WorkspaceID, fmt.Sprintf("feat-%s-1", app.ID)))
			Expect(err).To(MatchError(model.ErrEnvNotFound))
		})
	})

	Describe("sharing the source namespace", func() {
		var (
			app       *bkmsapp.Application
			sourceEnv *model.Environment
		)

		BeforeEach(func() {
			app = dbfactory.Application(ctx, appStore)
			sourceEnv = dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		})

		createShared := func() (*model.Environment, error) {
			return service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
				App: app, SourceEnv: sourceEnv, DisplayName: "shared", Creator: "alice", NsType: bkmsenv.NsTypeShared,
			})
		}

		It("reuses the source namespace with a resource prefix and skips namespace initialization", func() {
			featEnv, err := createShared()
			Expect(err).NotTo(HaveOccurred())
			Expect(featEnv.NsSharing.ResPrefix).To(MatchRegexp(`^f[a-z0-9]{4}$`))

			expectedEnv := deriveFeatureEnv(sourceEnv, model.Environment{
				ID:          featEnv.ID,
				Name:        fmt.Sprintf("feat-%s-1", app.ID),
				DisplayName: "shared",
				OwnerAppID:  app.ID,
				Creator:     "alice",
			})
			expectedEnv.Cluster.Namespace = sourceEnv.Cluster.Namespace
			expectedEnv.NsSharing = featEnv.NsSharing
			storedEnv, err := envStore.GetByID(ctx, featEnv.ID)
			Expect(err).NotTo(HaveOccurred())
			expectEnvironmentsEqual(storedEnv, expectedEnv)
			// nsInitializer 没有设置期望，被调用时 mock 会直接失败
		})

		It("regenerates the resource prefix when it collides with another feature env", func() {
			mockey.PatchConvey("resource-prefix-collision", GinkgoT(), func() {
				mockey.Mock(resname.GenEnvPrefix).Return(
					mockey.Sequence("fab12", nil).Times(2).Then("fcd34", nil),
				).Build()

				first, err := createShared()
				Expect(err).NotTo(HaveOccurred())
				Expect(first.NsSharing.ResPrefix).To(Equal("fab12"))
				second, err := createShared()
				Expect(err).NotTo(HaveOccurred())
				Expect(second.NsSharing.ResPrefix).To(Equal("fcd34"))
				Expect(second.Cluster.Namespace).To(Equal(first.Cluster.Namespace))
			})
		})

		It("skips resource prefixes equal to a traffic lane name of the source env", func() {
			mockey.PatchConvey("resource-prefix-lane-conflict", GinkgoT(), func() {
				mockey.Mock((*trafficmanager.StubTrafficManager).ListTrafficLanes).Return(
					[]*trafficmanager.TrafficLane{{LaneName: "fab12"}}, nil,
				).Build()
				mockey.Mock(resname.GenEnvPrefix).Return(
					mockey.Sequence("fab12", nil).Then("fcd34", nil),
				).Build()

				featEnv, err := createShared()
				Expect(err).NotTo(HaveOccurred())
				Expect(featEnv.NsSharing.ResPrefix).To(Equal("fcd34"))
			})
		})

		It("rejects an app name too long for prefixed resource names", func() {
			app.Name = strings.Repeat("a", 42)
			_, err := createShared()
			Expect(errors.Is(err, bkmsenv.ErrInvalidFeatureEnvInput)).To(BeTrue())
			Expect(err).To(MatchError(ContainSubstring("too long to share namespace")))

			featureEnvs, err := envStore.List(ctx, model.FeatEnvsOf(app.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(featureEnvs).To(BeEmpty())
		})

		It("rejects a source env without a namespace", func() {
			sourceEnv.Cluster.Namespace = ""
			_, err := createShared()
			Expect(errors.Is(err, bkmsenv.ErrInvalidFeatureEnvInput)).To(BeTrue())
			Expect(err).To(MatchError(ContainSubstring("has no cluster namespace to share")))
		})
	})

	It("reports required fields using their input field names", func() {
		_, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{})
		Expect(errors.Is(err, bkmsenv.ErrInvalidFeatureEnvInput)).To(BeTrue())
		Expect(err).To(MatchError(And(
			ContainSubstring("App is required"),
			ContainSubstring("SourceEnv is required"),
			ContainSubstring("NsType is required"),
		)))
	})

	It("rejects an unsupported namespace type", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		_, err := service.Create(ctx, bkmsenv.CreateFeatureEnvInput{
			App: app, SourceEnv: sourceEnv, DisplayName: "invalid", Creator: "alice", NsType: "unknown",
		})
		Expect(errors.Is(err, bkmsenv.ErrInvalidFeatureEnvInput)).To(BeTrue())
		Expect(err).To(MatchError(ContainSubstring("NsType is not a supported value")))
	})
})

func expectEnvironmentsEqual(actual, expected *model.Environment) {
	GinkgoHelper()

	actualCopy, expectedCopy := *actual, *expected
	for _, env := range []*model.Environment{&actualCopy, &expectedCopy} {
		env.CreatedAt = time.Time{}
		env.UpdatedAt = time.Time{}
		env.AppIDs = nil
		env.Status = ""
	}
	Expect(actualCopy).To(Equal(expectedCopy))
}

func deriveFeatureEnv(sourceEnv *model.Environment, overrides model.Environment) *model.Environment {
	env := &model.Environment{
		ID:          overrides.ID,
		TenantID:    sourceEnv.TenantID,
		Name:        overrides.Name,
		DisplayName: overrides.DisplayName,
		Type:        sourceEnv.Type,
		WorkspaceID: sourceEnv.WorkspaceID,
		Kind:        model.EnvironmentKindFeature,
		OwnerAppID:  overrides.OwnerAppID,
		SourceEnvID: sourceEnv.ID,
		Cluster:     sourceEnv.Cluster,
		Description: overrides.Description,
		Creator:     overrides.Creator,
	}
	env.Cluster.Namespace = env.Name
	return env
}

func expectedOwnerLabels(app *bkmsapp.Application, envName string) map[string]string {
	return map[string]string{
		bkmsenv.FeatureEnvNSLabelWorkspaceID: app.WorkspaceID,
		bkmsenv.FeatureEnvNSLabelEnvName:     envName,
		bkmsenv.FeatureEnvNSLabelAppID:       app.ID,
		bkmsenv.FeatureEnvNSLabelController:  bkmsenv.FeatureEnvNSControllerValue,
	}
}
