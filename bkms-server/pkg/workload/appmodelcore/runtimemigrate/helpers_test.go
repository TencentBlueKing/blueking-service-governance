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

package runtimemigrate_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
)

type dbFixture struct {
	db         *mongo.Database
	appStore   *bkmsapp.ApplicationStore
	modelStore *appmodel.AppModelStore
	defStore   *appcfg.AppConfigFileDefStore
	fileStore  *appcfg.AppConfigFileStore
}

func newDBFixture() *dbFixture {
	Expect(testutil.CleanupMetaColl(bkmsapp.AppMeta)).To(Succeed())
	Expect(testutil.CleanupMetaColl(appmodel.AppModelMeta)).To(Succeed())
	Expect(testutil.CleanupMetaColl(appcfg.AppConfigFileDefMeta)).To(Succeed())
	Expect(testutil.CleanupMetaColl(appcfg.AppConfigFileMeta)).To(Succeed())

	db := testutil.NewDB(GinkgoT())
	return &dbFixture{
		db:         db,
		appStore:   store.Of(db, bkmsapp.AppMeta),
		modelStore: store.Of(db, appmodel.AppModelMeta),
		defStore:   store.Of(db, appcfg.AppConfigFileDefMeta),
		fileStore:  store.Of(db, appcfg.AppConfigFileMeta),
	}
}

func (f *dbFixture) insertLegacyTrpc(
	ctx context.Context,
	workspaceID, appID, specLang, modelLang string,
) (*bkmsapp.Application, *appmodel.AppModel, *appcfg.AppConfigFileDef) {
	app := &bkmsapp.Application{
		ID:          appID,
		WorkspaceID: workspaceID,
		Name:        appID,
		DisplayName: "Display-" + appID,
		Type:        bkmsapp.AppTypeTRPC,
	}
	if specLang != "" {
		app.TrpcSpec = &bkmsapp.TrpcSpec{Language: specLang}
	}
	Expect(f.appStore.Create(ctx, app)).To(Succeed())

	model := &appmodel.AppModel{
		AppID: appID,
		Workload: appmodel.Workload{
			Type:    appmodel.WorkloadTypeTrpc,
			Name:    appID,
			Command: []string{"/bin/app"},
			TrpcConfig: appmodel.TrpcConfig{
				Language: modelLang,
			},
		},
	}
	Expect(f.modelStore.Create(ctx, model)).To(Succeed())

	def := f.insertFrameworkDef(ctx, appID, "trpc_go.yaml", "/usr/local/trpc/bin")
	return app, model, def
}

func (f *dbFixture) insertLegacyTaf(
	ctx context.Context,
	workspaceID, appID string,
) (*bkmsapp.Application, *appmodel.AppModel, *appcfg.AppConfigFileDef) {
	app := &bkmsapp.Application{
		ID:          appID,
		WorkspaceID: workspaceID,
		Name:        appID,
		DisplayName: "Display-" + appID,
		Type:        bkmsapp.AppTypeTAF,
	}
	Expect(f.appStore.Create(ctx, app)).To(Succeed())

	model := &appmodel.AppModel{
		AppID: appID,
		Workload: appmodel.Workload{
			Type:    appmodel.WorkloadTypeTaf,
			Name:    appID,
			Command: []string{"/usr/local/taf/bin/server"},
		},
	}
	Expect(f.modelStore.Create(ctx, model)).To(Succeed())

	def := f.insertFrameworkDef(ctx, appID, "config.conf", "/usr/local/taf/conf")
	return app, model, def
}

func (f *dbFixture) insertNativeBKMSApp(
	ctx context.Context,
	workspaceID, appID, framework, language string,
) (*bkmsapp.Application, *appmodel.AppModel) {
	app := &bkmsapp.Application{
		ID:          appID,
		WorkspaceID: workspaceID,
		Name:        appID,
		DisplayName: "Display-" + appID,
		Type:        bkmsapp.AppTypeBKMSApp,
		Framework:   framework,
		Language:    language,
	}
	Expect(f.appStore.Create(ctx, app)).To(Succeed())

	model := &appmodel.AppModel{
		AppID: appID,
		Workload: appmodel.Workload{
			Name:                   appID,
			FrameworkConfig:        map[string]any{},
			FrameworkConfigVersion: appruntime.FrameworkConfigVersionV1,
		},
	}
	Expect(f.modelStore.Create(ctx, model)).To(Succeed())

	switch framework {
	case appruntime.FrameworkTRPC:
		f.insertFrameworkDef(ctx, appID, "trpc_go.yaml", "/usr/local/trpc/bin")
	case appruntime.FrameworkTAF:
		f.insertFrameworkDef(ctx, appID, "config.conf", "/usr/local/taf/conf")
	}
	return app, model
}

func (f *dbFixture) insertHelmApp(ctx context.Context, workspaceID, appID, appType string) *bkmsapp.Application {
	app := &bkmsapp.Application{
		ID:          appID,
		WorkspaceID: workspaceID,
		Name:        appID,
		DisplayName: "Display-" + appID,
		Type:        appType,
	}
	Expect(f.appStore.Create(ctx, app)).To(Succeed())
	return app
}

func (f *dbFixture) insertFrameworkDef(
	ctx context.Context,
	appID, name, mountDir string,
) *appcfg.AppConfigFileDef {
	def := &appcfg.AppConfigFileDef{
		ID:                 bson.NewObjectID(),
		AppID:              appID,
		Name:               name,
		MountDir:           mountDir,
		ConfigKind:         appcfg.ConfigKindFramework,
		EnableEnvVarRender: true,
		Creator:            "system",
	}
	Expect(f.defStore.Create(ctx, def)).To(Succeed())
	return def
}

func (f *dbFixture) insertDefaultFile(
	ctx context.Context,
	appID string,
	defID bson.ObjectID,
	content string,
) *appcfg.AppConfigFile {
	file := &appcfg.AppConfigFile{
		ID:      bson.NewObjectID(),
		DefID:   defID,
		AppID:   appID,
		EnvName: appcfg.EnvNameDefault,
		Type:    appcfg.AppConfigFileTypeNormal,
		VersionedContent: appcfg.VersionedContent{
			Content: lo.ToPtr(content),
			Format:  appcfg.FileFormatYAML,
		},
		Creator: "system",
	}
	Expect(f.fileStore.Create(ctx, file)).To(Succeed())
	return file
}
