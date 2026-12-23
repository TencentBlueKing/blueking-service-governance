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

package bkiam

import (
	"context"

	iamsdk "github.com/TencentBlueKing/iam-go-sdk"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkiam/role"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	cloudapiiam "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/iam"
	cloudapiiamtypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/iam/types"
)

// fakeIAMClient is an in-memory IAMClient used for IAMService unit tests.
//
// It records the most recent invocation arguments per method and returns
// pre-configured stub values. By default every operation succeeds with
// canned IDs; tests may override individual fields to simulate failures
// or to inspect call arguments.
type fakeIAMClient struct {
	// Pre-configured return values
	gradeManagerID int
	userGroupID    int
	createGMErr    error
	listMembers    []cloudapiiamtypes.UserMember
	noUserGroups   bool

	// Captured arguments
	gotCreateGMUsers      []string
	gotAddGMMembers       []string
	gotDeleteGMMembers    []string
	gotAddUGMembers       []string
	gotAddUGExpiredAt     int
	gotDeleteUGMembers    []string
	gotGrantedScopesCalls int
	gotGrantedScopes      []cloudapiiamtypes.AuthorizationScope
	gotRevokedActions     []string
	gotDeletedUserGroups  []int
	gotDeletedGM          int
	gotIsAllowedRequest   iamsdk.Request
	grantErr              error
	revokeErr             error
	addUGMembersErr       error

	// Counters for action checks
	isAllowedReturn      bool
	multiActionsResponse map[string]map[string]bool
}

var _ cloudapiiam.IAMClient = (*fakeIAMClient)(nil)

// newFakeIAMClient builds a fakeIAMClient with sensible defaults.
func newFakeIAMClient() *fakeIAMClient {
	return &fakeIAMClient{
		gradeManagerID:  100,
		userGroupID:     1000,
		listMembers:     []cloudapiiamtypes.UserMember{{ID: "alice"}, {ID: "bob"}},
		isAllowedReturn: true,
	}
}

func (f *fakeIAMClient) CreateGradeManager(
	_ context.Context, _, _ string, members []string, _ []cloudapiiamtypes.AuthorizationScope,
) (*int, error) {
	if f.createGMErr != nil {
		return nil, f.createGMErr
	}
	f.gotCreateGMUsers = append([]string(nil), members...)
	id := f.gradeManagerID
	return &id, nil
}

func (f *fakeIAMClient) UpdateGradeManager(
	_ context.Context, _ int, _, _ string, _ []cloudapiiamtypes.AuthorizationScope,
) error {
	return nil
}

func (f *fakeIAMClient) DeleteGradeManager(_ context.Context, gradeManagerID int) error {
	f.gotDeletedGM = gradeManagerID
	return nil
}

func (f *fakeIAMClient) GetGradeManagerByName(_ context.Context, _ string) (*int, error) {
	id := f.gradeManagerID
	return &id, nil
}

func (f *fakeIAMClient) AddGradeManagerMembers(_ context.Context, _ int, members []string) error {
	f.gotAddGMMembers = append([]string(nil), members...)
	return nil
}

func (f *fakeIAMClient) DeleteGradeManagerMembers(_ context.Context, _ int, members []string) error {
	f.gotDeleteGMMembers = append([]string(nil), members...)
	return nil
}

func (f *fakeIAMClient) CreateUserGroups(
	_ context.Context, _ int, groups ...cloudapiiamtypes.UserGroupParam,
) ([]cloudapiiamtypes.UserGroup, error) {
	if f.noUserGroups {
		return nil, nil
	}
	out := make([]cloudapiiamtypes.UserGroup, len(groups))
	for i, g := range groups {
		out[i] = cloudapiiamtypes.UserGroup{
			ID: f.userGroupID + i, Name: g.Name, Description: g.Description, Readonly: g.Readonly,
		}
	}
	return out, nil
}

func (f *fakeIAMClient) DeleteUserGroup(_ context.Context, userGroupID int) error {
	f.gotDeletedUserGroups = append(f.gotDeletedUserGroups, userGroupID)
	return nil
}

func (f *fakeIAMClient) GrantUserGroupPolicies(
	_ context.Context, _ int, scopes []cloudapiiamtypes.AuthorizationScope,
) error {
	f.gotGrantedScopesCalls++
	if f.grantErr != nil {
		return f.grantErr
	}
	f.gotGrantedScopes = scopes
	return nil
}

func (f *fakeIAMClient) RevokeUserGroupActions(_ context.Context, _ int, _ string, actionIDs []string) error {
	if f.revokeErr != nil {
		return f.revokeErr
	}
	f.gotRevokedActions = append([]string(nil), actionIDs...)
	return nil
}

func (f *fakeIAMClient) AddUserGroupMembers(
	_ context.Context, _ int, members []string, expiredAt int,
) error {
	f.gotAddUGMembers = append([]string(nil), members...)
	f.gotAddUGExpiredAt = expiredAt
	return f.addUGMembersErr
}

func (f *fakeIAMClient) DeleteUserGroupMembers(_ context.Context, _ int, members []string) error {
	f.gotDeleteUGMembers = append([]string(nil), members...)
	return nil
}

func (f *fakeIAMClient) ListUserGroupMembers(
	_ context.Context, _ int,
) ([]cloudapiiamtypes.UserMember, error) {
	return f.listMembers, nil
}

func (f *fakeIAMClient) IsAllowed(_ context.Context, request iamsdk.Request) (bool, error) {
	f.gotIsAllowedRequest = request
	return f.isAllowedReturn, nil
}

func (f *fakeIAMClient) BatchResourceMultiActionsAllowed(
	_ context.Context, _ iamsdk.MultiActionRequest, resourcesList []iamsdk.Resources,
) (map[string]map[string]bool, error) {
	if f.multiActionsResponse != nil {
		return f.multiActionsResponse, nil
	}
	results := make(map[string]map[string]bool, len(resourcesList))
	for _, resources := range resourcesList {
		if len(resources) == 0 {
			continue
		}
		results[resources[0].ID] = map[string]bool{}
	}
	return results, nil
}

var _ = Describe("IAMService", func() {
	const workspaceID = "ws-001"

	var (
		ctx           context.Context
		client        *fakeIAMClient
		gradeManagers *role.GradeManagerStore
		svc           *IAMService
		originCfg     *config.Config
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		client = newFakeIAMClient()
		gradeManagers = testutil.NewStore(GinkgoT(), role.GradeManagerMeta)
		svc = NewIAMService(client, testutil.NewDB(GinkgoT()))

		// IAMService reads config.G.BkIAMSystemIDs.Bkms when building IAM
		// requests; populate a minimal config and restore on AfterEach.
		originCfg = config.G
		config.G = &config.Config{
			BkIAMSystemIDs: config.BkIAMSystemIDsConfig{
				Bkms:      "bkms",
				BkCI:      "bk_ci",
				BCS:       "bk_bcs",
				BkMonitor: "bk_monitor",
				BkLog:     "bk_log",
				BkRepo:    "bk_repo",
				BSCP:      "bk_bscp",
				BkCC:      "bk_cmdb",
			},
		}
	})

	AfterEach(func() {
		config.G = originCfg
		Expect(testutil.CleanupMetaColl(role.GradeManagerMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(role.RoleMeta)).To(Succeed())
	})

	Context("workspace admin lifecycle", func() {
		It("creates a workspace admin role with grade manager and members", func() {
			data := WorkspaceData{WorkspaceID: workspaceID, WorkspaceName: "ws-001-name"}
			users := []string{"alice", "bob"}

			r, err := svc.CreateWorkspaceAdmin(ctx, data, users)
			Expect(err).NotTo(HaveOccurred())
			Expect(r).NotTo(BeNil())
			Expect(r.RoleCode).To(Equal(role.BuiltinRoleCode.Admin))
			Expect(r.IsGradeManager).To(BeTrue())
			Expect(r.WorkspaceID).To(Equal(workspaceID))
			Expect(r.Scope.ResourceType).To(Equal(role.WorkspaceResourceType))

			// grade manager record should be persisted
			wgm, err := gradeManagers.Get(ctx, role.ByWorkspace(workspaceID))
			Expect(err).NotTo(HaveOccurred())
			Expect(wgm.GradeManagerID).To(Equal(client.gradeManagerID))

			// members should be passed through to user group
			Expect(client.gotAddUGMembers).To(Equal(users))
			Expect(client.gotAddUGExpiredAt).To(Equal(cloudapiiam.NeverExpireTimestamp))
		})

		It("returns the existing admin role when called twice (idempotent)", func() {
			data := WorkspaceData{WorkspaceID: workspaceID}
			first, err := svc.CreateWorkspaceAdmin(ctx, data, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())

			// Second call must short-circuit and return the same role.
			second, err := svc.CreateWorkspaceAdmin(ctx, data, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())
			Expect(second.ID).To(Equal(first.ID))
		})

		It("propagates grade manager creation errors", func() {
			client.createGMErr = errors.New("iam down")
			_, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, nil)
			Expect(err).To(HaveOccurred())
			Expect(errors.Cause(err).Error()).To(ContainSubstring("iam down"))
		})

		It("returns an error when IAM creates no user groups", func() {
			client.noUserGroups = true
			_, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, nil)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("empty result"))
		})

		It("updates workspace admin scopes against an existing grade manager", func() {
			_, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())
			grantsBefore := client.gotGrantedScopesCalls

			err = svc.UpdateWorkspaceAdmin(ctx, WorkspaceData{
				WorkspaceID: workspaceID,
				BKCI:        &BKCIOptions{ProjectID: "p1", ProjectName: "p1-name"},
			})
			Expect(err).NotTo(HaveOccurred())
			// Update should grant policies on the admin user group at least once.
			Expect(client.gotGrantedScopesCalls).To(BeNumerically(">", grantsBefore))
		})
	})

	Context("workspace builtin roles", func() {
		It("creates only missing builtin roles and returns the full set", func() {
			_, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())

			roles, err := svc.CreateWorkspaceScopeBuiltinRoles(ctx, WorkspaceData{WorkspaceID: workspaceID})
			Expect(err).NotTo(HaveOccurred())
			// Should have the builtin set excluding the admin grade manager role.
			Expect(len(roles)).To(Equal(len(role.WorkspaceScopeBuiltinRoles)))

			// Calling it again should be a no-op (no extra role rows created).
			rolesAgain, err := svc.CreateWorkspaceScopeBuiltinRoles(ctx, WorkspaceData{WorkspaceID: workspaceID})
			Expect(err).NotTo(HaveOccurred())
			Expect(len(rolesAgain)).To(Equal(len(roles)))
		})
	})

	Context("role list / get / members", func() {
		It("lists workspace-scope roles filtered by scope", func() {
			_, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())

			scope := role.PermissionScope{ResourceType: role.WorkspaceResourceType, ResourceID: workspaceID}
			roles, err := svc.ListRoles(ctx, workspaceID, scope)
			Expect(err).NotTo(HaveOccurred())
			Expect(len(roles)).To(BeNumerically(">=", 1))
		})

		It("lists role members from the underlying user group", func() {
			r, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())

			members, err := svc.ListRoleMembers(ctx, r.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(members).To(Equal([]string{"alice", "bob"}))
		})

		It("adds users to a grade-manager role both at GM and UG layers", func() {
			r, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())

			Expect(svc.AddRoleForUsers(ctx, r.ID, []string{"carol"})).To(Succeed())
			Expect(client.gotAddGMMembers).To(Equal([]string{"carol"}))
			Expect(client.gotAddUGMembers).To(Equal([]string{"carol"}))
		})

		It("removes users from a grade-manager role both at GM and UG layers", func() {
			r, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())

			Expect(svc.DeleteRoleForUsers(ctx, r.ID, []string{"alice"})).To(Succeed())
			Expect(client.gotDeleteGMMembers).To(Equal([]string{"alice"}))
			Expect(client.gotDeleteUGMembers).To(Equal([]string{"alice"}))
		})
	})

	Context("permission checks", func() {
		It("delegates WorkspaceCreateIsAllowed to the IAM client", func() {
			allowed, err := svc.WorkspaceCreateIsAllowed(ctx, "alice")
			Expect(err).NotTo(HaveOccurred())
			Expect(allowed).To(BeTrue())

			client.isAllowedReturn = false
			allowed, err = svc.WorkspaceCreateIsAllowed(ctx, "alice")
			Expect(err).NotTo(HaveOccurred())
			Expect(allowed).To(BeFalse())
		})

		It("returns batched results for AppsMultiActionsAllowed", func() {
			client.multiActionsResponse = map[string]map[string]bool{
				"app-1": {"view_app": true},
				"app-2": {"view_app": false},
			}
			res, err := svc.AppsMultiActionsAllowed(
				ctx, "alice", workspaceID, []string{"app-1", "app-2"}, []string{"view_app"},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(res["app-1"]["view_app"]).To(BeTrue())
			Expect(res["app-2"]["view_app"]).To(BeFalse())
		})

		It("checks an env under its workspace and env type path", func() {
			_, err := svc.EnvActionIsAllowed(ctx, "alice", workspaceID, "production", "env-oid", "view_env")
			Expect(err).NotTo(HaveOccurred())
			resources := client.gotIsAllowedRequest.Resources
			Expect(resources).To(HaveLen(1))
			Expect(resources[0].Type).To(Equal("env"))
			Expect(resources[0].ID).To(Equal("env-oid"))
			// 前缀仍为 /workspace,{id}/，只授权到空间节点的旧策略照样命中
			Expect(resources[0].Attribute[pathAttrKey]).
				To(Equal("/workspace," + workspaceID + "/env_type,production/"))
		})

		It("returns batched env results keyed by env ID", func() {
			client.multiActionsResponse = map[string]map[string]bool{
				"env-1": {"view_env": true},
				"env-2": {"view_env": false},
			}
			res, err := svc.EnvsActionAllowed(ctx, "alice", workspaceID, []EnvRef{
				{EnvID: "env-1", EnvType: "test"}, {EnvID: "env-2", EnvType: "production"}, {EnvID: "env-3"},
			}, "view_env")
			Expect(err).NotTo(HaveOccurred())
			Expect(res).To(Equal(map[string]bool{"env-1": true, "env-2": false, "env-3": false}))
		})

		It("checks an app-env action with both resources in one request", func() {
			_, err := svc.AppEnvActionIsAllowed(
				ctx, "alice", workspaceID, "app-1", "test", "env-oid", "deploy_app_to_env",
			)
			Expect(err).NotTo(HaveOccurred())
			req := client.gotIsAllowedRequest
			Expect(req.Action.ID).To(Equal("deploy_app_to_env"))
			Expect(req.Resources).To(HaveLen(2))
			Expect(req.Resources[0].Type).To(Equal("app"))
			Expect(req.Resources[0].ID).To(Equal("app-1"))
			Expect(req.Resources[1].Type).To(Equal("env"))
			Expect(req.Resources[1].ID).To(Equal("env-oid"))
		})
	})

	Context("custom roles", func() {
		var data CustomRoleData

		BeforeEach(func() {
			_, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())
			data = CustomRoleData{
				WorkspaceID:   workspaceID,
				WorkspaceName: "ws",
				Permissions:   []role.Permission{role.Perm.SpaceView, role.Perm.AppView, role.Perm.EnvDeploy},
				AppScope:      role.AppScope{Mode: role.AppScopeAll},
				EnvScope:      role.EnvScope{Mode: role.EnvScopeTypes, EnvTypes: []string{"test"}},
			}
		})

		It("creates a user group and grants policies", func() {
			r, err := svc.CreateCustomRole(ctx, "non-prod", "desc", data, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(r.IsCustom()).To(BeTrue())
			Expect(r.RoleCode).To(MatchRegexp(`^custom-[0-9a-z]{1,6}$`))
			Expect(r.Name).To(Equal(role.GenWorkspaceRoleName(workspaceID, r.RoleCode)))
			Expect(client.gotGrantedScopes).To(Equal(GenCustomRoleAuthScopes(data)))
			// 新建时没有旧授权，不需要撤销
			Expect(client.gotRevokedActions).To(BeEmpty())

			got, err := svc.GetRole(ctx, r.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.DisplayName).To(Equal("non-prod"))
			Expect(got.RoleCode).To(Equal(r.RoleCode))
		})

		It("revokes old policies before granting new ones on update", func() {
			r, err := svc.CreateCustomRole(ctx, "non-prod", "", data, nil)
			Expect(err).NotTo(HaveOccurred())

			data.EnvScope = role.EnvScope{Mode: role.EnvScopeTypes, EnvTypes: []string{"development"}}
			updated, err := svc.UpdateCustomRole(ctx, r.ID, "dev-only", "", data)
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.DisplayName).To(Equal("dev-only"))
			Expect(client.gotRevokedActions).To(ContainElements("deploy_app_to_env", "view_app", "view_env"))
			Expect(client.gotGrantedScopes).To(Equal(GenCustomRoleAuthScopes(data)))

			got, err := svc.GetRole(ctx, r.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.DisplayName).To(Equal("dev-only"))
			Expect(got.EnvScope.EnvTypes).To(Equal([]string{"development"}))
		})

		It("keeps the old definition when revoking fails, so pruning or retrying does not skip the role", func() {
			r, err := svc.CreateCustomRole(ctx, "non-prod", "", data, nil)
			Expect(err).NotTo(HaveOccurred())

			client.revokeErr = errors.New("iam unavailable")
			updatedData := data
			updatedData.EnvScope = role.EnvScope{Mode: role.EnvScopeTypes, EnvTypes: []string{"development"}}
			_, err = svc.UpdateCustomRole(ctx, r.ID, "dev-only", "", updatedData)
			Expect(err).To(HaveOccurred())

			got, err := svc.GetRole(ctx, r.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.DisplayName).To(Equal("non-prod"))
			Expect(got.EnvScope.EnvTypes).To(Equal([]string{"test"}))
		})

		It("keeps the new definition when granting fails, so the same update can be retried", func() {
			r, err := svc.CreateCustomRole(ctx, "non-prod", "", data, nil)
			Expect(err).NotTo(HaveOccurred())

			client.grantErr = errors.New("iam unavailable")
			data.EnvScope = role.EnvScope{Mode: role.EnvScopeTypes, EnvTypes: []string{"development"}}
			_, err = svc.UpdateCustomRole(ctx, r.ID, "dev-only", "", data)
			Expect(err).To(HaveOccurred())
			got, err := svc.GetRole(ctx, r.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.EnvScope.EnvTypes).To(Equal([]string{"development"}))

			// 原样再提交一次即可补齐授权
			client.grantErr = nil
			_, err = svc.UpdateCustomRole(ctx, r.ID, "dev-only", "", data)
			Expect(err).NotTo(HaveOccurred())
			Expect(client.gotGrantedScopes).To(Equal(GenCustomRoleAuthScopes(data)))
		})

		It("refuses to modify or delete built-in roles", func() {
			admin, err := svc.getAdminRoleFromStorage(ctx, workspaceID)
			Expect(err).NotTo(HaveOccurred())
			_, err = svc.UpdateCustomRole(ctx, admin.ID, "x", "", data)
			Expect(errors.Is(err, ErrNotCustomRole)).To(BeTrue())
			Expect(errors.Is(svc.DeleteCustomRole(ctx, admin.ID), ErrNotCustomRole)).To(BeTrue())
		})

		It("adds the initial members to the user group", func() {
			_, err := svc.CreateCustomRole(ctx, "non-prod", "", data, []string{"bob", "carol"})
			Expect(err).NotTo(HaveOccurred())
			Expect(client.gotAddUGMembers).To(Equal([]string{"bob", "carol"}))
		})

		It("rolls back the user group and role record when adding initial members fails", func() {
			client.addUGMembersErr = errors.New("iam unavailable")
			_, err := svc.CreateCustomRole(ctx, "non-prod", "", data, []string{"bob"})
			Expect(err).To(HaveOccurred())
			Expect(client.gotDeletedUserGroups).To(HaveLen(1))

			allRoles, err := svc.ListRoles(
				ctx,
				workspaceID,
				role.PermissionScope{ResourceType: role.WorkspaceResourceType, ResourceID: workspaceID},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(allRoles).To(HaveLen(1))
		})

		It("rolls back the user group and role record when initial grant fails", func() {
			client.grantErr = errors.New("iam unavailable")
			_, err := svc.CreateCustomRole(ctx, "non-prod", "desc", data, nil)
			Expect(err).To(HaveOccurred())
			Expect(client.gotDeletedUserGroups).To(HaveLen(1))

			allRoles, err := svc.ListRoles(
				ctx,
				workspaceID,
				role.PermissionScope{ResourceType: role.WorkspaceResourceType, ResourceID: workspaceID},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(allRoles).To(HaveLen(1))
			Expect(allRoles[0].IsCustom()).To(BeFalse())
		})

		It("deletes the user group and the role record", func() {
			r, err := svc.CreateCustomRole(ctx, "non-prod", "", data, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(svc.DeleteCustomRole(ctx, r.ID)).To(Succeed())
			Expect(client.gotDeletedUserGroups).To(ContainElement(r.UserGroupID))
			_, err = svc.GetRole(ctx, r.ID)
			Expect(err).To(HaveOccurred())
		})
	})

	Context("workspace teardown", func() {
		It("deletes user groups, role rows, grade manager and its record", func() {
			r, err := svc.CreateWorkspaceAdmin(ctx, WorkspaceData{WorkspaceID: workspaceID}, []string{"alice"})
			Expect(err).NotTo(HaveOccurred())
			expectedUGID := r.UserGroupID

			Expect(svc.DeleteAllRolesByWorkspaceID(ctx, workspaceID)).To(Succeed())

			// User group should have been deleted via the IAM client.
			Expect(client.gotDeletedUserGroups).To(ContainElement(expectedUGID))
			// Grade manager record should have been removed from local store.
			_, err = gradeManagers.Get(ctx, role.ByWorkspace(workspaceID))
			Expect(err).To(HaveOccurred())
		})
	})
})
