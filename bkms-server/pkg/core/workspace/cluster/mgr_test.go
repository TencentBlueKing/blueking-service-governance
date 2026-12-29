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

package cluster_test

import (
	"context"
	"strings"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const (
	tokenA = "bkt-aaaaaaaaaaaaaaaa1111" //nolint:gosec // G101: 测试用的假 Token
	tokenB = "bkt-bbbbbbbbbbbbbbbb2222" //nolint:gosec // G101: 测试用的假 Token
)

var _ = Describe("Workspace cluster", func() {
	var (
		ctx           context.Context
		tokenMgr      *cluster.WorkspaceTokenMgr
		clusterMgr    *cluster.WorkspaceClusterMgr
		tokenProvider *cluster.TokenProvider
		envSvc        *bkmsenv.EnvService
		tokenStore    *cluster.TokenStore
		wcStore       *cluster.WorkspaceClusterStore
		workspaceID   string
		projectID     string
		bcsClient     *fakeBCS
	)

	mustCreateToken := func(token string) *cluster.ClusterToken {
		t, err := tokenMgr.Create(ctx, token)
		Expect(err).NotTo(HaveOccurred())
		return t
	}

	mustRegister := func(ref cluster.TokenRef, clusterIDs ...string) *cluster.RegisterResult {
		result, err := clusterMgr.Register(ctx, projectID, clusterIDs, ref)
		Expect(err).NotTo(HaveOccurred())
		return result
	}

	BeforeEach(func() {
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("ws-admin"))
		app := fxtest.New(GinkgoT(), bkmsenv.FxModule, fx.Populate(&envSvc))
		app.RequireStart()
		DeferCleanup(app.RequireStop)

		tokenStore = testutil.NewStore(GinkgoT(), cluster.TokenMeta)
		wcStore = testutil.NewStore(GinkgoT(), cluster.WorkspaceClusterMeta)
		workspaceID = "ws-" + stringx.Random(8)
		projectID = "proj-" + stringx.Random(8)
		db := testutil.NewDB(GinkgoT())
		tokenProvider = cluster.NewTokenProvider(db)
		tokenMgr = cluster.NewWorkspaceTokenMgr(db, workspaceID)

		bcsClient = &fakeBCS{
			StubApiClient: bcs.NewStub(auth.User{}),
			clusters: []bcs.Cluster{
				{ID: "BCS-K8S-00001", Name: "dedicated-1", Type: "single", Status: "RUNNING"},
				{ID: "BCS-K8S-00002", Name: "dedicated-2", Type: "single", Status: "RUNNING"},
				{ID: "BCS-K8S-00003", Name: "shared", Type: "virtual", Status: "RUNNING", IsShared: true},
			},
		}
		mockey.Mock(bcs.New).Return(bcs.Client(bcsClient), nil).Build()
		clusterMgr = cluster.NewWorkspaceClusterMgr(db, workspaceID)
	})

	AfterEach(func() {
		mockey.UnPatchAll()
		Expect(testutil.CleanupMetaColl(cluster.TokenMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(cluster.WorkspaceClusterMeta)).To(Succeed())
		cluster.ResetHooksForTest()
	})

	Describe("WorkspaceTokenMgr.Create", func() {
		It("should make the first token default and mask it", func() {
			first := mustCreateToken(tokenA)
			second := mustCreateToken(tokenB)

			Expect(first.IsDefault).To(BeTrue())
			Expect(second.IsDefault).To(BeFalse())
			Expect(first.Masked()).To(Equal("bkt-****1111"))
			Expect(first.Creator).To(Equal("ws-admin"))
		})

		It("should store the token encrypted", func() {
			t := mustCreateToken(tokenA)

			var raw bson.M
			err := testutil.NewDB(GinkgoT()).Collection(cluster.TokenMeta.Collection).
				FindOne(ctx, bson.M{"_id": t.ID}).Decode(&raw)
			Expect(err).NotTo(HaveOccurred())
			Expect(raw["token"]).NotTo(Equal(tokenA))

			got, err := tokenStore.Get(ctx, store.ByID(t.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Token).To(Equal(tokenA))
		})

		It("should trim spaces and reject duplicated tokens", func() {
			mustCreateToken(tokenA)

			_, err := tokenMgr.Create(ctx, "  "+tokenA+"\n")

			Expect(errors.Is(err, cluster.ErrTokenExists)).To(BeTrue())
		})

		It("should allow the same token in another workspace", func() {
			mustCreateToken(tokenA)

			otherMgr := cluster.NewWorkspaceTokenMgr(testutil.NewDB(GinkgoT()), "ws-"+stringx.Random(8))
			t, err := otherMgr.Create(ctx, tokenA)

			Expect(err).NotTo(HaveOccurred())
			Expect(t.IsDefault).To(BeTrue())
		})

		DescribeTable("should reject invalid tokens",
			func(token string) {
				_, err := tokenMgr.Create(ctx, token)
				Expect(errors.Is(err, cluster.ErrTokenInvalid)).To(BeTrue())
			},
			Entry("empty", "   "),
			Entry("inner space", "bkt abc"),
			Entry("non ascii", "bkt-令牌"),
		)
	})

	Describe("WorkspaceTokenMgr.Replace", func() {
		It("should replace the value and keep the default flag", func() {
			t := mustCreateToken(tokenA)

			before, after, err := tokenMgr.Replace(ctx, t.ID.Hex(), tokenB)

			Expect(err).NotTo(HaveOccurred())
			Expect(before.Masked()).To(Equal("bkt-****1111"))
			Expect(after.Masked()).To(Equal("bkt-****2222"))
			got, err := tokenStore.Get(ctx, store.ByID(t.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Token).To(Equal(tokenB))
			Expect(got.IsDefault).To(BeTrue())
		})

		It("should reject a value used by another token", func() {
			mustCreateToken(tokenA)
			t := mustCreateToken(tokenB)

			_, _, err := tokenMgr.Replace(ctx, t.ID.Hex(), tokenA)

			Expect(errors.Is(err, cluster.ErrTokenExists)).To(BeTrue())
		})

		It("should not find a token of another workspace", func() {
			t := mustCreateToken(tokenA)

			otherMgr := cluster.NewWorkspaceTokenMgr(testutil.NewDB(GinkgoT()), "ws-other")
			_, _, err := otherMgr.Replace(ctx, t.ID.Hex(), tokenB)

			Expect(errors.Is(err, cluster.ErrTokenNotFound)).To(BeTrue())
		})
	})

	Describe("WorkspaceTokenMgr.SetDefault", func() {
		It("should move the default flag", func() {
			first := mustCreateToken(tokenA)
			second := mustCreateToken(tokenB)

			t, err := tokenMgr.SetDefault(ctx, second.ID.Hex())

			Expect(err).NotTo(HaveOccurred())
			Expect(t.IsDefault).To(BeTrue())
			defaults, err := tokenStore.List(ctx, cluster.DefaultToken(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(defaults).To(HaveLen(1))
			Expect(defaults[0].ID).To(Equal(second.ID))
			Expect(defaults[0].ID).NotTo(Equal(first.ID))
		})

		It("should restore the previous default token when setting the new one fails", func() {
			first := mustCreateToken(tokenA)
			second := mustCreateToken(tokenB)
			var origin func(*cluster.TokenStore, context.Context, any, ...store.Opt) error
			failed := false
			mockey.Mock((*cluster.TokenStore).Update, mockey.OptGeneric).To(
				func(s *cluster.TokenStore, ctx context.Context, target any, opts ...store.Opt) error {
					if !failed {
						failed = true
						return errors.New("connection reset")
					}
					return origin(s, ctx, target, opts...)
				},
			).Origin(&origin).Build()

			_, err := tokenMgr.SetDefault(ctx, second.ID.Hex())

			Expect(err).To(MatchError(ContainSubstring("connection reset")))
			defaults, err := tokenStore.List(ctx, cluster.DefaultToken(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(defaults).To(ConsistOf(HaveField("ID", first.ID)))
		})

		It("should enforce at most one default token per workspace by index", func() {
			mustCreateToken(tokenA)

			err := tokenStore.Create(ctx, &cluster.ClusterToken{
				WorkspaceID: workspaceID, Token: tokenB, Fingerprint: "other", IsDefault: true,
			})

			Expect(errors.Is(err, store.ErrDuplicate)).To(BeTrue())
		})
	})

	Describe("WorkspaceTokenMgr.Delete", func() {
		It("should delete an unused token", func() {
			t := mustCreateToken(tokenA)

			_, err := tokenMgr.Delete(ctx, t.ID.Hex())

			Expect(err).NotTo(HaveOccurred())
			exists, err := tokenStore.Exists(ctx, store.ByID(t.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(exists).To(BeFalse())
		})

		It("should reject deleting a token used by clusters and list them", func() {
			t := mustCreateToken(tokenA)
			mustRegister(cluster.TokenRef{TokenID: t.ID.Hex()}, "BCS-K8S-00001")

			_, err := tokenMgr.Delete(ctx, t.ID.Hex())

			var inUse *cluster.TokenInUseError
			Expect(errors.As(err, &inUse)).To(BeTrue())
			Expect(inUse.Clusters).To(Equal([]cluster.ClusterRef{
				{ClusterID: "BCS-K8S-00001", ClusterName: "dedicated-1"},
			}))
		})

		It("should reject deleting a token used by clusters when the id is in upper case", func() {
			t := mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001").Token
			upperID := strings.ToUpper(t.ID.Hex())
			Expect(upperID).NotTo(Equal(t.ID.Hex()), "the id must contain a-f to cover the case")

			_, err := tokenMgr.Delete(ctx, upperID)

			Expect(errors.Is(err, cluster.ErrTokenInUse)).To(BeTrue())
			exists, err := tokenStore.Exists(ctx, store.ByID(t.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(exists).To(BeTrue())
		})
	})

	Describe("WorkspaceTokenMgr.List", func() {
		It("should count clusters using each token", func() {
			t := mustCreateToken(tokenA)
			mustCreateToken(tokenB)
			mustRegister(cluster.TokenRef{TokenID: t.ID.Hex()}, "BCS-K8S-00001", "BCS-K8S-00002")

			result, err := tokenMgr.List(ctx)

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Tokens).To(HaveLen(2))
			Expect(result.ClusterCounts).To(Equal(map[string]int{t.ID.Hex(): 2}))
		})
	})

	Describe("WorkspaceTokenMgr.CountClusters", func() {
		It("should count clusters using the token regardless of id case", func() {
			t := mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001", "BCS-K8S-00002").Token
			mustRegister(cluster.TokenRef{Token: tokenB}, "BCS-K8S-00003")

			n, err := tokenMgr.CountClusters(ctx, strings.ToUpper(t.ID.Hex()))

			Expect(err).NotTo(HaveOccurred())
			Expect(n).To(Equal(2))
		})
	})

	Describe("WorkspaceClusterMgr.Register", func() {
		It("should register clusters with a new token, including shared clusters", func() {
			result := mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001", "BCS-K8S-00003")

			Expect(result.Token.IsDefault).To(BeTrue())
			Expect(result.TokenCreated).To(BeTrue())
			Expect(result.Clusters).To(HaveLen(2))
			shared, err := wcStore.Get(ctx, cluster.ByCluster(workspaceID, "BCS-K8S-00003"))
			Expect(err).NotTo(HaveOccurred())
			Expect(shared.IsShared).To(BeTrue())
			Expect(shared.ClusterName).To(Equal("shared"))
			Expect(shared.TokenID).To(Equal(result.Token.ID.Hex()))
		})

		It("should reuse an existing token with the same value", func() {
			t := mustCreateToken(tokenA)

			result := mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")

			Expect(result.Token.ID).To(Equal(t.ID))
			Expect(result.TokenCreated).To(BeFalse())
			n, err := tokenStore.Count(ctx, cluster.InWorkspace(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(n).To(BeEquivalentTo(1))
		})

		It("should discard the new token when creating clusters fails", func() {
			mockey.Mock((*cluster.WorkspaceClusterStore).CreateMany, mockey.OptGeneric).
				Return(errors.New("db down")).Build()

			_, err := clusterMgr.Register(ctx, projectID, []string{"BCS-K8S-00001"}, cluster.TokenRef{Token: tokenA})

			Expect(err).To(HaveOccurred())
			n, err := tokenStore.Count(ctx, cluster.InWorkspace(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(n).To(BeZero())
		})

		It("should keep an existing token when creating clusters fails", func() {
			mustCreateToken(tokenA)
			mockey.Mock((*cluster.WorkspaceClusterStore).CreateMany, mockey.OptGeneric).
				Return(errors.New("db down")).Build()

			_, err := clusterMgr.Register(ctx, projectID, []string{"BCS-K8S-00001"}, cluster.TokenRef{Token: tokenA})

			Expect(err).To(HaveOccurred())
			n, err := tokenStore.Count(ctx, cluster.InWorkspace(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(n).To(BeEquivalentTo(1))
		})

		It("should reject clusters outside the bcs project without creating the token", func() {
			_, err := clusterMgr.Register(ctx, projectID,
				[]string{"BCS-K8S-00001", "BCS-K8S-99999"}, cluster.TokenRef{Token: tokenA})

			Expect(errors.Is(err, cluster.ErrClusterNotInProject)).To(BeTrue())
			n, err := tokenStore.Count(ctx, cluster.InWorkspace(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(n).To(BeZero())
		})

		It("should reject clusters already registered", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")

			_, err := clusterMgr.Register(ctx, projectID,
				[]string{"BCS-K8S-00001", "BCS-K8S-00002"}, cluster.TokenRef{Token: tokenA})

			Expect(errors.Is(err, cluster.ErrWorkspaceClusterExists)).To(BeTrue())
			n, err := wcStore.Count(ctx, cluster.InWorkspace(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(n).To(BeEquivalentTo(1))
		})

		DescribeTable("should require exactly one of tokenID and token",
			func(ref cluster.TokenRef) {
				_, err := clusterMgr.Register(ctx, projectID, []string{"BCS-K8S-00001"}, ref)
				Expect(errors.Is(err, cluster.ErrTokenRefInvalid)).To(BeTrue())
			},
			Entry("none", cluster.TokenRef{}),
			Entry("both", cluster.TokenRef{TokenID: bson.NewObjectID().Hex(), Token: tokenA}),
		)

		It("should reject an unknown token id", func() {
			_, err := clusterMgr.Register(ctx, projectID,
				[]string{"BCS-K8S-00001"}, cluster.TokenRef{TokenID: bson.NewObjectID().Hex()})

			Expect(errors.Is(err, cluster.ErrTokenNotFound)).To(BeTrue())
		})
	})

	Describe("WorkspaceClusterMgr.ListCandidates", func() {
		It("should list all project clusters and mark registered ones", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00003")

			candidates, err := clusterMgr.ListCandidates(ctx, projectID)

			Expect(err).NotTo(HaveOccurred())
			Expect(lo.Map(candidates, func(c cluster.Candidate, _ int) string { return c.ID })).
				To(Equal([]string{"BCS-K8S-00001", "BCS-K8S-00002", "BCS-K8S-00003"}))
			Expect(lo.Map(candidates, func(c cluster.Candidate, _ int) bool { return c.Registered })).
				To(Equal([]bool{false, false, true}))
		})

		It("should return nothing when the workspace has no bcs project", func() {
			candidates, err := clusterMgr.ListCandidates(ctx, "")

			Expect(err).NotTo(HaveOccurred())
			Expect(candidates).To(BeEmpty())
		})
	})

	Describe("WorkspaceClusterMgr.ListAvailable", func() {
		BeforeEach(func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00003", "BCS-K8S-00001")
		})

		It("should list all project clusters when the switch is off", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourcePlatform))

			clusters, err := clusterMgr.ListAvailable(ctx, projectID)

			Expect(err).NotTo(HaveOccurred())
			Expect(lo.Map(clusters, func(c bcs.Cluster, _ int) string { return c.ID })).
				To(Equal([]string{"BCS-K8S-00001", "BCS-K8S-00002", "BCS-K8S-00003"}))
		})

		It("should only list clusters registered to the workspace when the switch is on", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourceWorkspace))

			clusters, err := clusterMgr.ListAvailable(ctx, projectID)

			Expect(err).NotTo(HaveOccurred())
			Expect(lo.Map(clusters, func(c bcs.Cluster, _ int) string { return c.ID })).
				To(Equal([]string{"BCS-K8S-00001", "BCS-K8S-00003"}))
		})
	})

	Describe("WorkspaceClusterMgr.ListCapacities", func() {
		It("includes project clusters without environments and preserves partial results", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourcePlatform))
			bcsClient.timeoutClusterID = "BCS-K8S-00002"
			items, err := clusterMgr.ListCapacities(ctx, projectID, "proj")
			Expect(err).NotTo(HaveOccurred())
			Expect(bcsClient.listCalls).To(Equal(1))
			Expect(items).To(HaveLen(3))
			Expect(items[0].Capacity.CPU.Total).To(Equal(8.0))
			Expect(items[0].Envs).To(BeEmpty())
			Expect(items[1].Capacity.ClusterID).To(Equal("BCS-K8S-00002"))
			Expect(errors.Is(items[1].Err, context.DeadlineExceeded)).To(BeTrue())
			Expect(items[2].ClusterName).To(Equal("shared"))
			Expect(items[2].Err).NotTo(HaveOccurred())
		})

		It("only returns registered clusters and their workspace environments in workspace mode", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourceWorkspace))
			items, err := clusterMgr.ListCapacities(ctx, projectID, "proj")
			Expect(err).NotTo(HaveOccurred())
			Expect(items).To(BeEmpty())
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			env := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
				WorkspaceID: workspaceID,
				Cluster: &envmodel.BizCluster{
					ProjectCode: "proj", ClusterID: "BCS-K8S-00001", Namespace: "ns-" + stringx.Random(6),
				},
			})
			items, err = clusterMgr.ListCapacities(ctx, projectID, "proj")
			Expect(err).NotTo(HaveOccurred())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Capacity.ClusterID).To(Equal("BCS-K8S-00001"))
			Expect(items[0].Envs).To(HaveLen(1))
			Expect(items[0].Envs[0].ID).To(Equal(env.ID.Hex()))
		})
	})

	Describe("WorkspaceClusterMgr.GetAvailable", func() {
		BeforeEach(func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00003")
		})

		It("should return any project cluster including shared ones when the switch is off", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourcePlatform))

			c, err := clusterMgr.GetAvailable(ctx, projectID, "BCS-K8S-00001")
			Expect(err).NotTo(HaveOccurred())
			Expect(c.Name).To(Equal("dedicated-1"))

			c, err = clusterMgr.GetAvailable(ctx, projectID, "BCS-K8S-00003")
			Expect(err).NotTo(HaveOccurred())
			Expect(c.IsShared).To(BeTrue())
		})

		It("should reject a cluster not registered to the workspace when the switch is on", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourceWorkspace))

			_, err := clusterMgr.GetAvailable(ctx, projectID, "BCS-K8S-00001")
			Expect(errors.Is(err, cluster.ErrClusterNotRegistered)).To(BeTrue())

			c, err := clusterMgr.GetAvailable(ctx, projectID, "BCS-K8S-00003")
			Expect(err).NotTo(HaveOccurred())
			Expect(c.ID).To(Equal("BCS-K8S-00003"))
		})

		DescribeTable("should reject a cluster outside the bcs project",
			func(bcsProjectID, clusterID string) {
				_, err := clusterMgr.GetAvailable(ctx, bcsProjectID, clusterID)

				Expect(errors.Is(err, cluster.ErrClusterNotInProject)).To(BeTrue())
			},
			Entry("unknown cluster", "proj-any", "BCS-K8S-99999"),
			Entry("empty bcs project id", "", "BCS-K8S-00001"),
		)
	})

	Describe("WorkspaceClusterMgr.SwitchToken", func() {
		It("should switch to another token", func() {
			result := mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")

			switched, err := clusterMgr.SwitchToken(ctx, "BCS-K8S-00001",
				cluster.TokenRef{Token: tokenB})

			Expect(err).NotTo(HaveOccurred())
			Expect(switched.TokenCreated).To(BeTrue())
			Expect(switched.Before.TokenID).To(Equal(result.Token.ID.Hex()))
			Expect(switched.After.TokenID).To(Equal(switched.Token.ID.Hex()))
			got, err := wcStore.Get(ctx, cluster.ByCluster(workspaceID, "BCS-K8S-00001"))
			Expect(err).NotTo(HaveOccurred())
			Expect(got.TokenID).To(Equal(switched.Token.ID.Hex()))
		})

		It("should not mark an existing token as created", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			t := mustCreateToken(tokenB)

			switched, err := clusterMgr.SwitchToken(ctx, "BCS-K8S-00001", cluster.TokenRef{Token: tokenB})

			Expect(err).NotTo(HaveOccurred())
			Expect(switched.TokenCreated).To(BeFalse())
			Expect(switched.Token.ID).To(Equal(t.ID))
		})

		It("should discard the new token when switching fails", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			mockey.Mock((*cluster.WorkspaceClusterStore).Update, mockey.OptGeneric).
				Return(errors.New("db down")).Build()

			_, err := clusterMgr.SwitchToken(ctx, "BCS-K8S-00001", cluster.TokenRef{Token: tokenB})

			Expect(err).To(HaveOccurred())
			n, err := tokenStore.Count(ctx, cluster.InWorkspace(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(n).To(BeEquivalentTo(1))
		})

		It("should reject a cluster not registered", func() {
			_, err := clusterMgr.SwitchToken(
				ctx,
				"BCS-K8S-00001",
				cluster.TokenRef{Token: tokenB},
			)

			Expect(errors.Is(err, cluster.ErrWorkspaceClusterNotFound)).To(BeTrue())
		})
	})

	Describe("WorkspaceClusterMgr.Remove and List", func() {
		expectedEnv := func(env *envmodel.Environment) cluster.ClusterEnv {
			return cluster.ClusterEnv{
				ID:          env.ID.Hex(),
				Name:        env.Name,
				DisplayName: env.DisplayName,
				Type:        env.Type,
			}
		}
		createEnvOn := func(clusterID string) *envmodel.Environment {
			return dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
				WorkspaceID: workspaceID,
				Cluster: &envmodel.BizCluster{
					ProjectCode: "proj", ClusterID: clusterID, Namespace: "ns-" + stringx.Random(6),
				},
			})
		}
		// 连续创建的环境 createdAt 只有毫秒精度，可能相同，排序用例需要显式设置
		setEnvCreatedAt := func(env *envmodel.Environment, createdAt time.Time) {
			_, err := testutil.NewDB(GinkgoT()).Collection(envmodel.EnvMeta.Collection).
				UpdateOne(ctx, bson.M{"_id": env.ID}, bson.M{"$set": bson.M{"createdAt": createdAt}})
			Expect(err).NotTo(HaveOccurred())
		}

		It("should list envs on each registered cluster", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001", "BCS-K8S-00002")
			first := createEnvOn("BCS-K8S-00001")
			second := createEnvOn("BCS-K8S-00001")

			result, err := clusterMgr.List(ctx, "")

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Clusters).To(HaveLen(2))
			Expect(result.Envs["BCS-K8S-00001"]).To(Equal([]cluster.ClusterEnv{
				expectedEnv(first), expectedEnv(second),
			}))
			Expect(result.Envs).NotTo(HaveKey("BCS-K8S-00002"))
			Expect(result.Tokens).To(HaveLen(1))
		})

		It("should list envs created before the cluster was registered", func() {
			env := createEnvOn("BCS-K8S-00001")
			createEnvOn("BCS-K8S-00003")

			result := mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001", "BCS-K8S-00002")

			Expect(result.Envs).To(Equal(map[string][]cluster.ClusterEnv{
				"BCS-K8S-00001": {expectedEnv(env)},
			}))
		})

		It("should list only clusters using the given token", func() {
			first := mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			mustRegister(cluster.TokenRef{Token: tokenB}, "BCS-K8S-00002")
			env := createEnvOn("BCS-K8S-00001")

			result, err := clusterMgr.List(ctx, first.Token.ID.Hex())

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Clusters).To(ConsistOf(HaveField("ClusterID", "BCS-K8S-00001")))
			Expect(result.Envs["BCS-K8S-00001"]).To(Equal([]cluster.ClusterEnv{expectedEnv(env)}))

			upperID := strings.ToUpper(first.Token.ID.Hex())
			result, err = clusterMgr.List(ctx, upperID)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Clusters).To(ConsistOf(HaveField("ClusterID", "BCS-K8S-00001")))
		})

		It("should include feature envs and order envs by creation time", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			source := createEnvOn("BCS-K8S-00001")
			feature := dbfactory.FeatEnv(ctx, envSvc,
				&bkmsapp.Application{ID: "app-" + stringx.Random(6), WorkspaceID: workspaceID}, source)
			other := createEnvOn("BCS-K8S-00001")
			base := time.Now().Add(-time.Hour)
			setEnvCreatedAt(source, base.Add(2*time.Minute))
			setEnvCreatedAt(feature, base)
			setEnvCreatedAt(other, base.Add(time.Minute))

			result, err := clusterMgr.List(ctx, "")

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Envs["BCS-K8S-00001"]).To(Equal([]cluster.ClusterEnv{
				expectedEnv(feature), expectedEnv(other), expectedEnv(source),
			}))
		})

		It("should list envs of only the given cluster in the workspace", func() {
			env := createEnvOn("BCS-K8S-00001")
			createEnvOn("BCS-K8S-00002")
			dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
				WorkspaceID: "ws-" + stringx.Random(8),
				Cluster: &envmodel.BizCluster{
					ProjectCode: "proj", ClusterID: "BCS-K8S-00001", Namespace: "ns-" + stringx.Random(6),
				},
			})

			envs, err := clusterMgr.ListEnvs(ctx, "BCS-K8S-00001")

			Expect(err).NotTo(HaveOccurred())
			Expect(envs).To(Equal([]cluster.ClusterEnv{expectedEnv(env)}))
		})

		It("should return an empty list when no env uses the cluster", func() {
			createEnvOn("BCS-K8S-00001")

			envs, err := clusterMgr.ListEnvs(ctx, "BCS-K8S-00003")

			Expect(err).NotTo(HaveOccurred())
			Expect(envs).NotTo(BeNil())
			Expect(envs).To(BeEmpty())
		})

		It("should reject removing a cluster used by envs", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			env := createEnvOn("BCS-K8S-00001")

			_, err := clusterMgr.Remove(ctx, "BCS-K8S-00001")

			var inUse *cluster.ClusterInUseError
			Expect(errors.As(err, &inUse)).To(BeTrue())
			Expect(inUse.Envs).To(Equal([]cluster.EnvRef{{Name: env.Name, DisplayName: env.DisplayName}}))
		})

		It("should reject removing a cluster when a pre-remove hook fails", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			var called []string
			Expect(cluster.RegisterPreRemoveHook("test.in_use", func(_ context.Context, wsID, clusterID string) error {
				called = append(called, wsID+"/"+clusterID)
				return &cluster.ClusterInUseError{PolarisBound: true}
			})).To(BeTrue())

			_, err := clusterMgr.Remove(ctx, "BCS-K8S-00001")

			var inUse *cluster.ClusterInUseError
			Expect(errors.As(err, &inUse)).To(BeTrue())
			Expect(inUse.PolarisBound).To(BeTrue())
			Expect(called).To(Equal([]string{workspaceID + "/BCS-K8S-00001"}))
			exists, err := wcStore.Exists(ctx, cluster.ByCluster(workspaceID, "BCS-K8S-00001"))
			Expect(err).NotTo(HaveOccurred())
			Expect(exists).To(BeTrue())
		})

		It("should not run pre-remove hooks when the cluster is used by envs", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			createEnvOn("BCS-K8S-00001")
			called := false
			Expect(cluster.RegisterPreRemoveHook("test.record", func(context.Context, string, string) error {
				called = true
				return nil
			})).To(BeTrue())

			_, err := clusterMgr.Remove(ctx, "BCS-K8S-00001")

			Expect(err).To(MatchError(cluster.ErrClusterInUse))
			Expect(called).To(BeFalse())
		})

		It("should remove an unused cluster", func() {
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")
			Expect(cluster.RegisterPreRemoveHook("test.pass", func(context.Context, string, string) error {
				return nil
			})).To(BeTrue())

			wc, err := clusterMgr.Remove(ctx, "BCS-K8S-00001")

			Expect(err).NotTo(HaveOccurred())
			Expect(wc.ClusterID).To(Equal("BCS-K8S-00001"))
			exists, err := wcStore.Exists(ctx, cluster.ByCluster(workspaceID, "BCS-K8S-00001"))
			Expect(err).NotTo(HaveOccurred())
			Expect(exists).To(BeFalse())
		})
	})

	Describe("TokenProvider and CheckRegistered", func() {
		It("should fail when config is not initialized", func() {
			origin := config.G
			config.G = nil
			DeferCleanup(func() { config.G = origin })

			_, err := tokenProvider.GetToken(ctx, workspaceID, "BCS-K8S-00001")

			Expect(err).To(MatchError(ContainSubstring("config is not initialized")))
		})

		It("should return the token assigned to the cluster when the switch is on", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourceWorkspace))
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")

			token, err := tokenProvider.GetToken(ctx, workspaceID, "BCS-K8S-00001")

			Expect(err).NotTo(HaveOccurred())
			Expect(token).To(Equal(tokenA))
		})

		It("should not fall back to the platform token for clusters not registered", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourceWorkspace))
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")

			_, err := tokenProvider.GetToken(ctx, "ws-other", "BCS-K8S-00001")

			Expect(errors.Is(err, cluster.ErrClusterNotRegistered)).To(BeTrue())
		})

		It("should not check cluster registration when the switch is off", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourcePlatform))

			Expect(clusterMgr.CheckRegisteredIfRequired(ctx, "BCS-K8S-00001")).To(Succeed())
		})

		It("should check cluster registration when the switch is on", func() {
			setBCSConfig(bcsConfig(config.ClusterTokenSourceWorkspace))
			mustRegister(cluster.TokenRef{Token: tokenA}, "BCS-K8S-00001")

			Expect(clusterMgr.CheckRegisteredIfRequired(ctx, "BCS-K8S-00001")).To(Succeed())
			err := clusterMgr.CheckRegisteredIfRequired(ctx, "BCS-K8S-00002")
			Expect(errors.Is(err, cluster.ErrClusterNotRegistered)).To(BeTrue())
		})
	})
})
