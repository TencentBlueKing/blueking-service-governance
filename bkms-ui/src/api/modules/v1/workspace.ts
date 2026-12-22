/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// Swagger：bkms-server Gin API 1.0
// BasePath：/v1
import type { Config } from '~/api/interceptors';
import type { NoInfer } from '~/api/ts-helpers';
import { v1Fetch } from '~/api/clients';
import type { GetUserStatisticsRequest, UserStatisticsOutputObj, ListWorkspacesRequest, WorkspaceInfoOutputObj, CreateWorkspaceRequest, WorkspaceDetailOutputObj, ListWorkspacesOverviewRequest, WorkspaceWithAppsOutputObj, GetWorkspaceRequest, DeleteWorkspaceRequest, EmptyOutput, GetWorkspaceImageRegistryCredentialRequest, ImageRegistryCredentialOutputObj, UpdateWorkspaceInfoRequest, ListWorkspaceLinkedSystemResRequest, LinkedSystemResOutputObj, DisableWorkspaceLinkedSystemResRequest, DisableWorkspaceLinkedSystemResOutputObj, ListWorkspaceRoleMemberGroupsRequest, RoleMemberGroupOutputObj, ListWorkspaceRoleUsersRequest, AddWorkspaceRoleUserRequest, SetWorkspaceStateRequest, SetWorkspaceStateOutputObj, RemoveWorkspaceUserRequest, ListWorkspaceEnvDeployersRequest, EnvDeployersOutputObj, ListWorkspaceRolesRequest, RoleOutputObj, CreateWorkspaceRoleRequest, UpdateWorkspaceRoleRequest, DeleteWorkspaceRoleRequest, RemoveWorkspaceRoleUserRequest, ListWorkspaceUsersRequest, WorkspaceUserOutputObj } from '~/@types/v1/workspace';

export const WorkspaceService = {
  /**
   * 获取用户统计信息
   *
   * @method GET
   * @path /user-statistics
   * @tag workspace
   * @response 200 GetUserStatisticsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getUserStatistics: async <Request extends GetUserStatisticsRequest = GetUserStatisticsRequest, ResponseData = UserStatisticsOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/user-statistics')(params, config),
  /**
   * 获取工作空间列表
   *
   * [bkms-cli 使用] 避免破坏性修改
   *
   * @method GET
   * @path /workspaces
   * @tag workspace
   * @param keyword query string 搜索关键词
   * @response 200 ListWorkspacesOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspaces: async <Request extends ListWorkspacesRequest = ListWorkspacesRequest, ResponseData = WorkspaceInfoOutputObj[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces')(params, config),
  /**
   * 创建工作空间
   *
   * 1. 级联创建/绑定蓝盾、BCS、镜像仓库、监控、日志等\n2. 初始化用户权限\n3. 写入 DB workspace\n4. 创建默认环境
   *
   * @method POST
   * @path /workspaces
   * @tag workspace
   * @param body body CreateWorkspaceInput required 创建工作空间请求
   * @response 200 CreateWorkspaceOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  createWorkspace: async <Request extends CreateWorkspaceRequest = CreateWorkspaceRequest, ResponseData = WorkspaceDetailOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces')(params, config),
  /**
   * 获取工作空间概览列表
   *
   * 含应用信息，按最近操作时间排序
   *
   * @method GET
   * @path /workspaces-overview
   * @tag workspace
   * @param limit query number required 返回的工作空间数量上限
   * @response 200 ListWorkspacesOverviewOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspacesOverview: async <Request extends ListWorkspacesOverviewRequest = ListWorkspacesOverviewRequest, ResponseData = WorkspaceWithAppsOutputObj[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces-overview')(params, config),
  /**
   * 获取指定工作空间的详细信息，包括基本信息、镜像仓库、蓝鲸关联系统信息等
   *
   * [bkms-cli 使用] 避免破坏性修改
   *
   * @method GET
   * @path /workspaces/{workspaceID}
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @response 200 GetWorkspaceOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getWorkspace: async <Request extends GetWorkspaceRequest = GetWorkspaceRequest, ResponseData = WorkspaceDetailOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}')(params, config),
  /**
   * 删除工作空间
   *
   * @method DELETE
   * @path /workspaces/{workspaceID}
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  deleteWorkspace: async <Request extends DeleteWorkspaceRequest = DeleteWorkspaceRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/workspaces/{workspaceID}')(params, config),
  /**
   * 获取工作空间镜像仓库凭据（含密码），需要空间编辑权限
   *
   * @method GET
   * @path /workspaces/{workspaceID}/image-registry/credential
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @response 200 GetWorkspaceImageRegistryCredentialOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getWorkspaceImageRegistryCredential: async <Request extends GetWorkspaceImageRegistryCredentialRequest = GetWorkspaceImageRegistryCredentialRequest, ResponseData = ImageRegistryCredentialOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/image-registry/credential')(params, config),
  /**
   * 更新工作空间信息
   *
   * @method PUT
   * @path /workspaces/{workspaceID}/info
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param body body UpdateWorkspaceInfoInput required 更新工作空间信息请求
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  updateWorkspaceInfo: async <Request extends UpdateWorkspaceInfoRequest = UpdateWorkspaceInfoRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/workspaces/{workspaceID}/info')(params, config),
  /**
   * 获取工作空间的关联资源
   *
   * @method GET
   * @path /workspaces/{workspaceID}/linked-system-resources
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @response 200 ListWorkspaceLinkedSystemResOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspaceLinkedSystemRes: async <Request extends ListWorkspaceLinkedSystemResRequest = ListWorkspaceLinkedSystemResRequest, ResponseData = LinkedSystemResOutputObj[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/linked-system-resources')(params, config),
  /**
   * 停用已停用工作空间的关联资源
   *
   * @method POST
   * @path /workspaces/{workspaceID}/linked-system-resources/disable
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param body body DisableWorkspaceLinkedSystemResInput required 停用关联资源请求
   * @response 200 DisableWorkspaceLinkedSystemResOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  disableWorkspaceLinkedSystemRes: async <Request extends DisableWorkspaceLinkedSystemResRequest = DisableWorkspaceLinkedSystemResRequest, ResponseData = DisableWorkspaceLinkedSystemResOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/linked-system-resources/disable')(params, config),
  /**
   * 获取工作空间下角色成员组列表
   *
   * @method GET
   * @path /workspaces/{workspaceID}/role-member-groups
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @response 200 ListWorkspaceRoleMemberGroupsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspaceRoleMemberGroups: async <Request extends ListWorkspaceRoleMemberGroupsRequest = ListWorkspaceRoleMemberGroupsRequest, ResponseData = RoleMemberGroupOutputObj[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/role-member-groups')(params, config),
  /**
   * 获取工作空间下某个角色的成员
   *
   * @method GET
   * @path /workspaces/{workspaceID}/roles/{roleCode}/users
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param roleCode path string required 角色 Code
   * @response 200 ListWorkspaceRoleUsersOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspaceRoleUsers: async <Request extends ListWorkspaceRoleUsersRequest = ListWorkspaceRoleUsersRequest, ResponseData = string[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/roles/{roleCode}/users')(params, config),
  /**
   * 授予用户工作空间下角色身份
   *
   * @method POST
   * @path /workspaces/{workspaceID}/roles/{roleCode}/users
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param roleCode path string required 角色 Code
   * @param body body AddWorkspaceRoleUserInput required 添加用户请求
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  addWorkspaceRoleUser: async <Request extends AddWorkspaceRoleUserRequest = AddWorkspaceRoleUserRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/roles/{roleCode}/users')(params, config),
  /**
   * 设置工作空间状态
   *
   * @method PATCH
   * @path /workspaces/{workspaceID}/state
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param body body SetWorkspaceStateInput required 设置工作空间状态请求
   * @response 200 SetWorkspaceStateOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  setWorkspaceState: async <Request extends SetWorkspaceStateRequest = SetWorkspaceStateRequest, ResponseData = SetWorkspaceStateOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.patch<Request, ResponseData>('/workspaces/{workspaceID}/state')(params, config),
  /**
   * 移除用户工作空间下角色身份
   *
   * @method DELETE
   * @path /workspaces/{workspaceID}/users/{userID}
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param userID path string required 用户 ID
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  removeWorkspaceUser: async <Request extends RemoveWorkspaceUserRequest = RemoveWorkspaceUserRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/workspaces/{workspaceID}/users/{userID}')(params, config),
  /**
   * 列出空间内各标准环境能部署的人，以及每人来自哪些角色、能部署哪些应用
   *
   * @method GET
   * @path /workspaces/{workspaceID}/env-deployers
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @response 200 ListWorkspaceEnvDeployersOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspaceEnvDeployers: async <Request extends ListWorkspaceEnvDeployersRequest = ListWorkspaceEnvDeployersRequest, ResponseData = EnvDeployersOutputObj[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/env-deployers')(params, config),
  /**
   * 获取工作空间的内置角色和自定义角色，包含权限、生效范围与成员数量
   *
   * @method GET
   * @path /workspaces/{workspaceID}/roles
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @response 200 ListWorkspaceRolesOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspaceRoles: async <Request extends ListWorkspaceRolesRequest = ListWorkspaceRolesRequest, ResponseData = RoleOutputObj[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/roles')(params, config),
  /**
   * 创建空白自定义角色，或克隆已有角色（复制权限与范围，不复制成员），仅空间管理员可操作
   *
   * @method POST
   * @path /workspaces/{workspaceID}/roles
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param body body CreateWorkspaceRoleInput required 创建角色请求
   * @response 200 WorkspaceRoleOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  createWorkspaceRole: async <Request extends CreateWorkspaceRoleRequest = CreateWorkspaceRoleRequest, ResponseData = RoleOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/roles')(params, config),
  /**
   * 修改自定义角色的名称、权限和生效范围，变更立即影响角色的全部成员，仅空间管理员可操作
   *
   * @method PUT
   * @path /workspaces/{workspaceID}/roles/{roleCode}
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param roleCode path string required 自定义角色 Code
   * @param body body UpdateWorkspaceRoleInput required 修改角色请求
   * @response 200 WorkspaceRoleOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  updateWorkspaceRole: async <Request extends UpdateWorkspaceRoleRequest = UpdateWorkspaceRoleRequest, ResponseData = RoleOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/workspaces/{workspaceID}/roles/{roleCode}')(params, config),
  /**
   * 删除自定义角色，成员失去该角色的全部权限，其他角色不受影响，仅空间管理员可操作
   *
   * @method DELETE
   * @path /workspaces/{workspaceID}/roles/{roleCode}
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param roleCode path string required 自定义角色 Code
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  deleteWorkspaceRole: async <Request extends DeleteWorkspaceRoleRequest = DeleteWorkspaceRoleRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/workspaces/{workspaceID}/roles/{roleCode}')(params, config),
  /**
   * 将用户移出某个角色，只离开该角色，其他角色不受影响，仅空间管理员可操作
   *
   * @method DELETE
   * @path /workspaces/{workspaceID}/roles/{roleCode}/users/{userID}
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param roleCode path string required 角色 Code
   * @param userID path string required 用户 ID
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  removeWorkspaceRoleUser: async <Request extends RemoveWorkspaceRoleUserRequest = RemoveWorkspaceRoleUserRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/workspaces/{workspaceID}/roles/{roleCode}/users/{userID}')(params, config),
  /**
   * 按成员列出空间内的角色、合并后的生效范围与是否可部署，可按角色筛选
   *
   * @method GET
   * @path /workspaces/{workspaceID}/users
   * @tag workspace
   * @param workspaceID path string required 工作空间 ID
   * @param roleCode query string 按角色 Code 筛选
   * @response 200 ListWorkspaceUsersOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspaceUsers: async <Request extends ListWorkspaceUsersRequest = ListWorkspaceUsersRequest, ResponseData = WorkspaceUserOutputObj[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/users')(params, config),
};
