/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// Swagger：bkms-server Gin API 1.0
// BasePath：/v1
import type { Config } from '~/api/interceptors';
import type { NoInfer } from '~/api/ts-helpers';
import { v1Fetch } from '~/api/clients';
import type { ListRoleBindingsRequest, RoleBindingOutput, AssignRolesRequest, ListRolesRequest, RoleOutput, RevokeRoleRequest, ListPlatRuntimeImagesRequest, PlatRuntimeImageOutput, CreatePlatRuntimeImageRequest, UpdatePlatRuntimeImageRequest, DeletePlatRuntimeImageRequest, SyncPlatRuntimeImageRequest, RefreshResultInfoOutputObj, ListPlatRuntimeImageTagsRequest, PaginatedRuntimeImageTagOutputObjs, ListPlatRuntimeImageUsagesRequest, ImageUsage, ListPlatWorkspacesRequest, PaginatedWorkspaceOutput, GetPlatWorkspaceStatsRequest, WorkspaceStatsOutput, GetPlatWorkspaceRequest, WorkspaceInfoOutput, GetWorkspaceRoleStatusRequest, RoleStatusOutput, GrantWorkspaceAdminRequest, RevokeWorkspaceAdminRequest, ListPlatCfgSwitchesRequest, PlatCfgSwitchOutput, UpdatePlatCfgSwitchRequest, GetPlatWorkspaceImageRegistryRequest, ImageRegistryOutput, UpdatePlatWorkspaceImageRegistryRequest } from '~/@types/v1/platmgt';

export const PlatmgtService = {
  /**
   * 查询平台管理员角色绑定列表
   *
   * @method GET
   * @path /plat-mgt/admins
   * @tag platmgt
   * @param keyword query string 用户名关键字
   * @response 200 ListRoleBindingsResponse OK
   * @response 400 GinErrorOutput Bad Request
   * @response 403 GinErrorOutput Forbidden
   * @response 500 GinErrorOutput Internal Server Error
   */
  listRoleBindings: async <Request extends ListRoleBindingsRequest = ListRoleBindingsRequest, ResponseData = RoleBindingOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/admins')(params, config),
  /**
   * 批量授予平台管理员角色（已存在则跳过）
   *
   * @method POST
   * @path /plat-mgt/admins
   * @tag platmgt
   * @param input body AssignRolesInput required 平台管理员角色批量授权参数
   * @response 204 unknown No Content
   * @response 400 GinErrorOutput Bad Request
   * @response 403 GinErrorOutput Forbidden
   * @response 500 GinErrorOutput Internal Server Error
   */
  assignRoles: async <Request extends AssignRolesRequest = AssignRolesRequest, ResponseData = unknown>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/plat-mgt/admins')(params, config),
  /**
   * 查询可分配的平台管理员角色列表
   *
   * @method GET
   * @path /plat-mgt/admins/roles
   * @tag platmgt
   * @response 200 ListRolesResponse OK
   * @response 403 GinErrorOutput Forbidden
   * @response 500 GinErrorOutput Internal Server Error
   */
  listRoles: async <Request extends ListRolesRequest = ListRolesRequest, ResponseData = RoleOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/admins/roles')(params, config),
  /**
   * 撤销平台管理员角色
   *
   * @method DELETE
   * @path /plat-mgt/admins/{username}
   * @tag platmgt
   * @param username path string required 平台管理员用户名
   * @response 204 unknown No Content
   * @response 400 GinErrorOutput Bad Request
   * @response 403 GinErrorOutput Forbidden
   * @response 500 GinErrorOutput Internal Server Error
   */
  revokeRole: async <Request extends RevokeRoleRequest = RevokeRoleRequest, ResponseData = unknown>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/plat-mgt/admins/{username}')(params, config),
  /**
   * 查询平台基础镜像列表
   *
   * @method GET
   * @path /plat-mgt/runtime-images
   * @tag platmgt
   * @param type query string required 镜像类型：builder / runner
   * @param keyword query string 搜索关键字
   * @response 200 ListPlatRuntimeImagesResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPlatRuntimeImages: async <Request extends ListPlatRuntimeImagesRequest = ListPlatRuntimeImagesRequest, ResponseData = PlatRuntimeImageOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/runtime-images')(params, config),
  /**
   * 添加平台基础镜像
   *
   * @method POST
   * @path /plat-mgt/runtime-images
   * @tag platmgt
   * @param body body CreatePlatRuntimeImageInput required 基础镜像参数
   * @response 200 PlatRuntimeImageResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  createPlatRuntimeImage: async <Request extends CreatePlatRuntimeImageRequest = CreatePlatRuntimeImageRequest, ResponseData = PlatRuntimeImageOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/plat-mgt/runtime-images')(params, config),
  /**
   * 编辑平台基础镜像描述
   *
   * @method PUT
   * @path /plat-mgt/runtime-images/{imageID}
   * @tag platmgt
   * @param imageID path string required 基础镜像 ID
   * @param body body UpdatePlatRuntimeImageInput required 描述信息
   * @response 204 unknown No Content
   * @response 400 GinErrorOutput Bad Request
   */
  updatePlatRuntimeImage: async <Request extends UpdatePlatRuntimeImageRequest = UpdatePlatRuntimeImageRequest, ResponseData = unknown>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/plat-mgt/runtime-images/{imageID}')(params, config),
  /**
   * 删除未被引用的平台基础镜像
   *
   * @method DELETE
   * @path /plat-mgt/runtime-images/{imageID}
   * @tag platmgt
   * @param imageID path string required 基础镜像 ID
   * @param name query string required 确认删除的完整镜像仓库地址，不含 Tag
   * @response 204 unknown No Content
   * @response 400 GinErrorOutput Bad Request
   */
  deletePlatRuntimeImage: async <Request extends DeletePlatRuntimeImageRequest = DeletePlatRuntimeImageRequest, ResponseData = unknown>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/plat-mgt/runtime-images/{imageID}')(params, config),
  /**
   * 同步平台基础镜像 Tag 快照
   *
   * @method POST
   * @path /plat-mgt/runtime-images/{imageID}/sync
   * @tag platmgt
   * @param imageID path string required 基础镜像 ID
   * @response 200 RefreshAppImagesOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  syncPlatRuntimeImage: async <Request extends SyncPlatRuntimeImageRequest = SyncPlatRuntimeImageRequest, ResponseData = RefreshResultInfoOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/plat-mgt/runtime-images/{imageID}/sync')(params, config),
  /**
   * 按自然降序查询平台基础镜像全量 Tag 列表
   *
   * @method GET
   * @path /plat-mgt/runtime-images/{imageID}/tags
   * @tag platmgt
   * @param imageID path string required 基础镜像 ID
   * @response 200 ListRuntimeImageTagsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPlatRuntimeImageTags: async <Request extends ListPlatRuntimeImageTagsRequest = ListPlatRuntimeImageTagsRequest, ResponseData = PaginatedRuntimeImageTagOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/runtime-images/{imageID}/tags')(params, config),
  /**
   * 查询平台基础镜像的应用引用
   *
   * @method GET
   * @path /plat-mgt/runtime-images/{imageID}/usages
   * @tag platmgt
   * @param imageID path string required 基础镜像 ID
   * @response 200 ListPlatRuntimeImageUsagesResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPlatRuntimeImageUsages: async <Request extends ListPlatRuntimeImageUsagesRequest = ListPlatRuntimeImageUsagesRequest, ResponseData = ImageUsage[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/runtime-images/{imageID}/usages')(params, config),
  /**
   * 查询平台空间列表
   *
   * @method GET
   * @path /plat-mgt/workspaces
   * @tag platmgt
   * @param keyword query string 搜索关键词，匹配空间 ID / 空间名称
   * @param state query string 空间状态过滤：Ready / Processing / Disabled
   * @param tenantID query string 租户 ID 过滤，为空时返回全部租户的工作空间
   * @param sortBy query string 排序字段：id / displayName / updatedAt
   * @param sortOrder query string 排序方向：asc / desc
   * @param page query number required 页码，从 1 开始
   * @param pageSize query number required 每页数量，支持 5/10/20/50/100
   * @response 200 ListWorkspacesResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPlatWorkspaces: async <Request extends ListPlatWorkspacesRequest = ListPlatWorkspacesRequest, ResponseData = PaginatedWorkspaceOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/workspaces')(params, config),
  /**
   * 查询平台工作空间数据统计
   *
   * @method GET
   * @path /plat-mgt/workspaces/statistics
   * @tag platmgt
   * @response 200 WorkspaceStatsResponse OK
   * @response 403 GinErrorOutput Forbidden
   */
  getPlatWorkspaceStats: async <Request extends GetPlatWorkspaceStatsRequest = GetPlatWorkspaceStatsRequest, ResponseData = WorkspaceStatsOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/workspaces/statistics')(params, config),
  /**
   * 查询平台空间详情
   *
   * @method GET
   * @path /plat-mgt/workspaces/{workspaceID}
   * @tag platmgt
   * @param workspaceID path string required 工作空间 ID
   * @response 200 GetWorkspaceResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  getPlatWorkspace: async <Request extends GetPlatWorkspaceRequest = GetPlatWorkspaceRequest, ResponseData = WorkspaceInfoOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/workspaces/{workspaceID}')(params, config),
  /**
   * 查询指定用户在目标空间是否拥有指定角色
   *
   * @method GET
   * @path /plat-mgt/workspaces/{workspaceID}/admins
   * @tag platmgt
   * @param workspaceID path string required 工作空间 ID
   * @param roleCode query string required 角色 Code
   * @param username query string required 用户名
   * @response 200 GetRoleStatusResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  getWorkspaceRoleStatus: async <Request extends GetWorkspaceRoleStatusRequest = GetWorkspaceRoleStatusRequest, ResponseData = RoleStatusOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/workspaces/{workspaceID}/admins')(params, config),
  /**
   * 为当前用户授予目标空间管理员身份
   *
   * @method POST
   * @path /plat-mgt/workspaces/{workspaceID}/admins
   * @tag platmgt
   * @param workspaceID path string required 工作空间 ID
   * @param body body GrantAdminInput required 管理员授权参数
   * @response 204 unknown No Content
   * @response 400 GinErrorOutput Bad Request
   */
  grantWorkspaceAdmin: async <Request extends GrantWorkspaceAdminRequest = GrantWorkspaceAdminRequest, ResponseData = unknown>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/plat-mgt/workspaces/{workspaceID}/admins')(params, config),
  /**
   * 退出目标空间管理员身份
   *
   * @method DELETE
   * @path /plat-mgt/workspaces/{workspaceID}/admins
   * @tag platmgt
   * @param workspaceID path string required 工作空间 ID
   * @response 204 unknown No Content
   * @response 400 GinErrorOutput Bad Request
   * @response 403 GinErrorOutput Forbidden
   * @response 404 GinErrorOutput Not Found
   * @response 500 GinErrorOutput Internal Server Error
   */
  revokeWorkspaceAdmin: async <Request extends RevokeWorkspaceAdminRequest = RevokeWorkspaceAdminRequest, ResponseData = unknown>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/plat-mgt/workspaces/{workspaceID}/admins')(params, config),
  /**
   * 查询空间的配置开关列表（配置管理 BSCP、七彩石），从未设置过的开关为关闭状态
   *
   * @method GET
   * @path /plat-mgt/workspaces/{workspaceID}/cfg-switches
   * @tag platmgt
   * @param workspaceID path string required 工作空间 ID
   * @response 200 PlatCfgSwitchListResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPlatCfgSwitches: async <Request extends ListPlatCfgSwitchesRequest = ListPlatCfgSwitchesRequest, ResponseData = PlatCfgSwitchOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/workspaces/{workspaceID}/cfg-switches')(params, config),
  /**
   * 设置空间的一项配置开关
   *
   * 关闭配置管理（BSCP）后，该空间下应用的配置管理接口全部不可用，且之后的部署不再注入 BSCP 容器
   *
   * @method PUT
   * @path /plat-mgt/workspaces/{workspaceID}/cfg-switches/{key}
   * @tag platmgt
   * @param workspaceID path string required 工作空间 ID
   * @param key path string required 开关标识：bscp / rainbowTConf
   * @param body body UpdatePlatCfgSwitchInput required 开关取值
   * @response 200 PlatCfgSwitchResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  updatePlatCfgSwitch: async <Request extends UpdatePlatCfgSwitchRequest = UpdatePlatCfgSwitchRequest, ResponseData = PlatCfgSwitchOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/plat-mgt/workspaces/{workspaceID}/cfg-switches/{key}')(params, config),
  /**
   * 查询空间当前生效的镜像仓库
   *
   * @method GET
   * @path /plat-mgt/workspaces/{workspaceID}/image-registry
   * @tag platmgt
   * @param workspaceID path string required 工作空间 ID
   * @response 200 ImageRegistryResponse OK
   * @response 404 GinErrorOutput Not Found
   */
  getPlatWorkspaceImageRegistry: async <Request extends GetPlatWorkspaceImageRegistryRequest = GetPlatWorkspaceImageRegistryRequest, ResponseData = ImageRegistryOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/plat-mgt/workspaces/{workspaceID}/image-registry')(params, config),
  /**
   * 切换空间的镜像仓库，或修改外部镜像仓库
   *
   * @method PUT
   * @path /plat-mgt/workspaces/{workspaceID}/image-registry
   * @tag platmgt
   * @param workspaceID path string required 工作空间 ID
   * @param body body UpdateImageRegistryInput required 镜像仓库信息
   * @response 200 ImageRegistryResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  updatePlatWorkspaceImageRegistry: async <Request extends UpdatePlatWorkspaceImageRegistryRequest = UpdatePlatWorkspaceImageRegistryRequest, ResponseData = ImageRegistryOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/plat-mgt/workspaces/{workspaceID}/image-registry')(params, config),
};
