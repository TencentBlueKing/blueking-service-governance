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

package appmodeldeploy

import (
	"context"

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	buildimage "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	imageregistry "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

var _ = Describe("Deploy build config association", func() {
	var (
		ctx     context.Context
		db      *mongo.Database
		svc     *Service
		app     *bkmsapp.Application
		repoKey string
	)

	createWorkspaceRegistry := func() {
		Expect(store.Of(db, workspace.Meta).Create(ctx, &workspace.Workspace{
			ID:                app.WorkspaceID,
			DisplayName:       "ws-" + stringx.Random(6),
			State:             workspace.StateReady,
			ImageRegistryType: imageregistry.ImageRegistryTypeBuiltin,
		})).To(Succeed())
		Expect(store.Of(db, imageregistry.ImageRegistryMeta).Create(ctx, &imageregistry.ImageRegistry{
			WorkspaceID: app.WorkspaceID,
			Type:        imageregistry.ImageRegistryTypeBuiltin,
			Registry:    "registry.example.com",
			Username:    "tester",
			Password:    "secret",
		})).To(Succeed())
	}

	insertSnapshot := func(tag string, buildConfigID *bson.ObjectID) {
		doc := bson.M{
			"repoKey": repoKey,
			"tag":     tag,
		}
		if buildConfigID != nil {
			doc["buildConfigID"] = *buildConfigID
		}
		_, err := store.Of(db, snapshot.ImageMeta).Collection().InsertOne(ctx, doc)
		Expect(err).NotTo(HaveOccurred())
	}

	BeforeEach(func() {
		db = testutil.NewDB(GinkgoT())
		ctx = testutil.NewDefaultTenantContext()
		appStore := store.Of(db, bkmsapp.AppMeta)
		workspaceID := "ws-" + stringx.Random(8)
		app, _ = dbfactory.TrpcApplication(
			ctx,
			&dbfactory.TrpcApplicationStores{AppStore: appStore},
			&dbfactory.TrpcApplicationOpts{
				WorkspaceID: workspaceID,
			},
		)
		createWorkspaceRegistry()
		info, err := snapshot.NewService(db).ResolveRepoKeyForApp(ctx, app.ID)
		Expect(err).NotTo(HaveOccurred())
		repoKey = info.RepoKey
		svc = &Service{db: db, snapshotService: snapshot.NewService(db)}
	})

	It("uses the caller-provided build config ID for build auto deploy even when the snapshot has no config", func() {
		current, err := buildimage.GetAppBuildConfig(ctx, db, app.ID)
		Expect(err).NotTo(HaveOccurred())
		insertSnapshot("v-build", nil)

		got, err := svc.resolveDeployBuildConfigID(ctx, app, DeployParams{
			ImageTag:                      "v-build",
			BuildConfigID:                 &current.ConfigID,
			SkipSnapshotBuildConfigLookup: true,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(got).NotTo(BeNil())
		Expect(*got).To(Equal(current.ConfigID))
	})

	It("copies the snapshot build config ID for direct appmodel deploys", func() {
		cfgID := bson.NewObjectID()
		insertSnapshot("v-existing", &cfgID)

		got, err := svc.resolveDeployBuildConfigID(ctx, app, DeployParams{ImageTag: "v-existing"})
		Expect(err).NotTo(HaveOccurred())
		Expect(got).NotTo(BeNil())
		Expect(*got).To(Equal(cfgID))
	})

	It("keeps the deploy record unassociated when the snapshot is missing or has no config", func() {
		insertSnapshot("v-empty", nil)

		got, err := svc.resolveDeployBuildConfigID(ctx, app, DeployParams{ImageTag: "v-empty"})
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(BeNil())

		got, err = svc.resolveDeployBuildConfigID(ctx, app, DeployParams{ImageTag: "v-missing"})
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(BeNil())
	})
})
