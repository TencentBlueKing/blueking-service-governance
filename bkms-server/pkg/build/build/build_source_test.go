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

package build_test

import (
	"context"
	"errors"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
)

var _ = Describe("CheckBuildSourceBranches", func() {
	var (
		ctx      context.Context
		db       *mongo.Database
		app      *bkmsapp.Application
		checked  []string
		checkErr error
	)
	target := &imagebuild.CodeRepo{Type: imagebuild.RepositoryTypeTGit, RepoAlias: "group/new"}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		app = &bkmsapp.Application{ID: bson.NewObjectID().Hex(), WorkspaceID: "ws", Type: bkmsapp.AppTypeBKMSApp}
		DeferCleanup(func() { Expect(imagebuild.DeleteAppBuildConfigs(ctx, db, app.ID)).To(Succeed()) })
		checked, checkErr = nil, nil
		mock := mockey.Mock(coderepo.CheckBranches).To(func(
			_ context.Context, _ *mongo.Database, spec coderepo.SaveSpec, branches []string,
		) (map[string]bool, error) {
			Expect(spec.WorkspaceID).To(Equal(app.WorkspaceID))
			Expect(spec.Alias).To(Equal(target.RepoAlias))
			checked = append([]string{}, branches...)
			return map[string]bool{"main": true, "release": false}, checkErr
		}).Build()
		DeferCleanup(mock.UnPatch)
	})

	It("matches active configurations in default-first order without changing them", func() {
		cfg := &imagebuild.AppBuildConfig{
			AppID: app.ID, SourceType: imagebuild.SourceTypeCodeRepository,
			CodeRepo: &imagebuild.CodeRepoConfig{
				CodeRepo:            imagebuild.CodeRepo{RepoAlias: "group/old"},
				CodeRepoBuildConfig: imagebuild.CodeRepoBuildConfig{DefaultBranch: "main"},
			},
		}
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, cfg, "tester")).To(Succeed())
		for _, name := range []string{"release", "deleted"} {
			write := cfg.ToBuildConfigWrite()
			write.ConfigName = name
			write.CodeRepo.DefaultBranch = name
			added, err := imagebuild.CreateBuildConfig(ctx, db, write, "tester")
			Expect(err).NotTo(HaveOccurred())
			if name == "deleted" {
				Expect(imagebuild.DeleteBuildConfig(ctx, db, app.ID, added.ConfigID, "tester")).To(Succeed())
			}
		}
		before, err := imagebuild.ListAppBuildConfigs(ctx, db, app.ID)
		Expect(err).NotTo(HaveOccurred())
		results, err := build.CheckBuildSourceBranches(ctx, db, app, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(checked).To(Equal([]string{"main", "release"}))
		Expect(
			serializer.NewCheckBuildSourceBranchesOutput(results).Data.Configs,
		).To(Equal([]serializer.BranchCheckResult{
			{ConfigID: cfg.ConfigID.Hex(), ConfigName: cfg.ConfigName, DefaultBranch: "main", BranchExists: true},
			{ConfigID: before[1].ConfigID.Hex(), ConfigName: "release", DefaultBranch: "release", BranchExists: false},
		}))
		Expect(imagebuild.ListAppBuildConfigs(ctx, db, app.ID)).To(Equal(before))
	})

	It("prepares the target for a pipeline source and propagates registration failures", func() {
		cfg := &imagebuild.AppBuildConfig{
			AppID: app.ID, SourceType: imagebuild.SourceTypePipeline,
			Pipeline: &imagebuild.PipelineConfig{PipelineID: "pipeline"},
		}
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, cfg, "tester")).To(Succeed())
		results, err := build.CheckBuildSourceBranches(ctx, db, app, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(checked).To(Equal([]string{}))
		Expect(
			serializer.NewCheckBuildSourceBranchesOutput(results).Data.Configs,
		).To(Equal([]serializer.BranchCheckResult{}))

		checkErr = errors.New("registration failed")
		_, err = build.CheckBuildSourceBranches(ctx, db, app, target)
		Expect(err).To(MatchError(checkErr))
	})

	It("rejects Helm applications before accessing the target repository", func() {
		app.Type = bkmsapp.AppTypeHelm
		_, err := build.CheckBuildSourceBranches(ctx, db, app, target)
		Expect(err).To(MatchError(build.ErrBranchCheckUnsupported))
		Expect(checked).To(BeNil())
	})
})
