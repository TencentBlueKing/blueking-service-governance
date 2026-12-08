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

package hooks_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
	appspechooks "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec/hooks"
)

var _ = Describe("Env delete hooks from appspec", func() {
	var diApp *fxtest.App
	var ctx context.Context
	var envSvc *bkmsenv.EnvService
	var appStore *bkmsapp.ApplicationStore
	var db *mongo.Database

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		bkmsenv.ResetHooksForTest()

		diApp = fxtest.New(
			GinkgoT(),
			bkmsenv.FxModule,
			fx.Populate(&envSvc),
		)
		diApp.RequireStart()
		db = testutil.NewDB(GinkgoT())
		appStore = testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
	})

	AfterEach(func() {
		bkmsenv.ResetHooksForTest()
		Expect(testutil.CleanupMetaColl(appspec.AppSpecMeta)).To(Succeed())
		Expect(testutil.CleanupCollection("environments")).To(Succeed())
		Expect(testutil.CleanupMetaColl(bkmsapp.AppMeta)).To(Succeed())
		diApp.RequireStop()
	})

	It("deletes the AppSpec of a feature environment", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		featureEnv := dbfactory.FeatEnv(ctx, envSvc, app, sourceEnv)
		Expect(appspec.SetEnv(ctx, db, &appspec.AppSpec{
			AppID:   app.ID,
			EnvName: featureEnv.Name,
		})).To(Succeed())

		hook := appspechooks.NewCleanupEnvSpecHook(db)
		Expect(hook(ctx, *featureEnv)).To(Succeed())

		_, err := store.Of(db, appspec.AppSpecMeta).Get(ctx, appspec.ByAppEnv(app.ID, featureEnv.Name))
		Expect(errors.Is(err, appspec.ErrAppSpecNotFound)).To(BeTrue())
	})

	It("deletes AppSpecs of all apps under a standard environment", func() {
		appA := dbfactory.Application(ctx, appStore)
		appB := dbfactory.Application(ctx, appStore)
		standardEnv := dbfactory.Env(ctx, envSvc, appA.WorkspaceID)
		for _, app := range []*bkmsapp.Application{appA, appB} {
			Expect(appspec.SetEnv(ctx, db, &appspec.AppSpec{
				AppID:   app.ID,
				EnvName: standardEnv.Name,
			})).To(Succeed())
		}

		hook := appspechooks.NewCleanupEnvSpecHook(db)
		Expect(hook(ctx, *standardEnv)).To(Succeed())

		for _, app := range []*bkmsapp.Application{appA, appB} {
			_, err := store.Of(db, appspec.AppSpecMeta).Get(ctx, appspec.ByAppEnv(app.ID, standardEnv.Name))
			Expect(errors.Is(err, appspec.ErrAppSpecNotFound)).To(BeTrue())
		}
	})

	It("is idempotent without an AppSpec", func() {
		app := dbfactory.Application(ctx, appStore)
		sourceEnv := dbfactory.Env(ctx, envSvc, app.WorkspaceID)
		featureEnv := dbfactory.FeatEnv(ctx, envSvc, app, sourceEnv)

		hook := appspechooks.NewCleanupEnvSpecHook(db)
		Expect(hook(ctx, *featureEnv)).To(Succeed())
	})

	It("registers the cleanup hook without conflicts", func() {
		Expect(bkmsenv.IsDeleteHookRegistered(appspechooks.CleanupEnvSpecHookName)).To(BeFalse())
		appspechooks.RegisterDeleteHooks(db)
		Expect(bkmsenv.IsDeleteHookRegistered(appspechooks.CleanupEnvSpecHookName)).To(BeTrue())
		// 重复注册不会覆盖或报错
		appspechooks.RegisterDeleteHooks(db)
		Expect(bkmsenv.IsDeleteHookRegistered(appspechooks.CleanupEnvSpecHookName)).To(BeTrue())
	})
})
