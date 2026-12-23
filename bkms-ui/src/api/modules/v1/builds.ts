/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// Swagger：bkms-server Gin API 1.0
// BasePath：/v1
import type { Config } from '~/api/interceptors';
import type { NoInfer } from '~/api/ts-helpers';
import { v1Fetch } from '~/api/clients';
import type { ListBuildConfigsRequest, BuildConfigDetailOutputObj, UpdateBuildConfigRequest, BuildConfigOutputObj, CreateBuildConfigRequest, GetBuildConfigRequest, UpdateBuildConfigContentRequest, DeleteBuildConfigRequest, CloneBuildConfigRequest, SetDefaultBuildConfigRequest, GetBuildSourceRequest, BuildSourceOutputObj, UpdateBuildSourceRequest, ListBuildRecordsRequest, PaginatedBuildRecordOutputObjs, CreateBuildRequest, BuildRecordOutputObj, DownloadBuildLogsRequest, StreamBuildLogsRequest, GetRecommendedImageTagRequest } from '~/@types/v1/builds';

export const BuildsService = {
  /**
   * 获取应用构建配置列表
   *
   * @method GET
   * @path /apps/{appID}/build-configs
   * @tag builds
   * @param appID path string required 应用 ID
   * @response 200 ListBuildConfigsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listBuildConfigs: async <Request extends ListBuildConfigsRequest = ListBuildConfigsRequest, ResponseData = BuildConfigDetailOutputObj[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/build-configs')(params, config),
  /**
   * 更新应用构建配置
   *
   * @method PUT
   * @path /apps/{appID}/build-configs
   * @tag builds
   * @param appID path string required 应用 ID
   * @param body body UpdateBuildConfigInput required 更新构建配置请求
   * @response 200 UpdateBuildConfigOutput OK
   * @response 400 GinErrorOutput Bad Request
   * @response 404 GinErrorOutput Not Found
   * @response 500 GinErrorOutput Internal Server Error
   */
  updateBuildConfig: async <Request extends UpdateBuildConfigRequest = UpdateBuildConfigRequest, ResponseData = BuildConfigOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/apps/{appID}/build-configs')(params, config),
  /**
   * 新增应用构建配置
   *
   * @method POST
   * @path /apps/{appID}/build-configs
   * @tag builds
   * @param appID path string required 应用 ID
   * @param body body SaveBuildConfigInput required 新增构建配置请求
   * @response 200 BuildConfigOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  createBuildConfig: async <Request extends CreateBuildConfigRequest = CreateBuildConfigRequest, ResponseData = BuildConfigDetailOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/build-configs')(params, config),
  /**
   * 获取应用构建配置详情
   *
   * @method GET
   * @path /apps/{appID}/build-configs/{configID}
   * @tag builds
   * @param appID path string required 应用 ID
   * @param configID path string required 构建配置 ID
   * @response 200 BuildConfigOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getBuildConfig: async <Request extends GetBuildConfigRequest = GetBuildConfigRequest, ResponseData = BuildConfigDetailOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/build-configs/{configID}')(params, config),
  /**
   * 更新应用构建配置内容
   *
   * @method PUT
   * @path /apps/{appID}/build-configs/{configID}
   * @tag builds
   * @param appID path string required 应用 ID
   * @param configID path string required 构建配置 ID
   * @param body body SaveBuildConfigInput required 更新构建配置请求
   * @response 200 BuildConfigOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  updateBuildConfigContent: async <Request extends UpdateBuildConfigContentRequest = UpdateBuildConfigContentRequest, ResponseData = BuildConfigDetailOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/apps/{appID}/build-configs/{configID}')(params, config),
  /**
   * 删除应用构建配置
   *
   * @method DELETE
   * @path /apps/{appID}/build-configs/{configID}
   * @tag builds
   * @param appID path string required 应用 ID
   * @param configID path string required 构建配置 ID
   * @response 204 unknown No Content
   * @response 400 GinErrorOutput Bad Request
   */
  deleteBuildConfig: async <Request extends DeleteBuildConfigRequest = DeleteBuildConfigRequest, ResponseData = unknown>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/apps/{appID}/build-configs/{configID}')(params, config),
  /**
   * 克隆应用构建配置
   *
   * @method POST
   * @path /apps/{appID}/build-configs/{configID}/clone
   * @tag builds
   * @param appID path string required 应用 ID
   * @param configID path string required 被克隆的构建配置 ID
   * @param body body CloneBuildConfigInput required 克隆构建配置请求
   * @response 200 BuildConfigOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  cloneBuildConfig: async <Request extends CloneBuildConfigRequest = CloneBuildConfigRequest, ResponseData = BuildConfigDetailOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/build-configs/{configID}/clone')(params, config),
  /**
   * 设置应用默认构建配置
   *
   * @method POST
   * @path /apps/{appID}/build-configs/{configID}/set-default
   * @tag builds
   * @param appID path string required 应用 ID
   * @param configID path string required 构建配置 ID
   * @response 200 BuildConfigOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  setDefaultBuildConfig: async <Request extends SetDefaultBuildConfigRequest = SetDefaultBuildConfigRequest, ResponseData = BuildConfigDetailOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/build-configs/{configID}/set-default')(params, config),
  /**
   * 获取应用构建来源
   *
   * @method GET
   * @path /apps/{appID}/build-source
   * @tag builds
   * @param appID path string required 应用 ID
   * @response 200 BuildSourceOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getBuildSource: async <Request extends GetBuildSourceRequest = GetBuildSourceRequest, ResponseData = BuildSourceOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/build-source')(params, config),
  /**
   * 修改应用构建来源
   *
   * @method PUT
   * @path /apps/{appID}/build-source
   * @tag builds
   * @param appID path string required 应用 ID
   * @param body body UpdateBuildSourceInput required 修改构建来源请求
   * @response 200 BuildSourceOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  updateBuildSource: async <Request extends UpdateBuildSourceRequest = UpdateBuildSourceRequest, ResponseData = BuildSourceOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/apps/{appID}/build-source')(params, config),
  /**
   * 获取应用构建记录列表
   *
   * @method GET
   * @path /apps/{appID}/builds
   * @tag builds
   * @param appID path string required 应用 ID
   * @param keyword query string 搜索关键字
   * @param buildConfigID query string 按构建配置 ID 筛选
   * @param page query number required 分页参数：页码，从 1 开始
   * @param pageSize query number required 分页参数：每页数量，支持 5/10/20/50/100
   * @response 200 ListBuildRecordsOutput OK
   * @response 400 GinErrorOutput Bad Request
   * @response 404 GinErrorOutput Not Found
   * @response 500 GinErrorOutput Internal Server Error
   */
  listBuildRecords: async <Request extends ListBuildRecordsRequest = ListBuildRecordsRequest, ResponseData = PaginatedBuildRecordOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/builds')(params, config),
  /**
   * 开始构建应用
   *
   * @method POST
   * @path /apps/{appID}/builds
   * @tag builds
   * @param appID path string required 应用 ID
   * @param body body CreateBuildInput required 创建构建请求
   * @response 200 CreateBuildOutput OK
   * @response 400 GinErrorOutput Bad Request
   * @response 404 GinErrorOutput Not Found
   * @response 500 GinErrorOutput Internal Server Error
   */
  createBuild: async <Request extends CreateBuildRequest = CreateBuildRequest, ResponseData = BuildRecordOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/builds')(params, config),
  /**
   * 下载应用构建日志
   *
   * @method GET
   * @path /apps/{appID}/builds/{buildID}/logs/download
   * @tag builds
   * @param appID path string required 应用 ID
   * @param buildID path string required 蓝盾构建 ID
   * @response 200 string binary log stream
   * @response 400 GinErrorOutput Bad Request
   */
  downloadBuildLogs: async <Request extends DownloadBuildLogsRequest = DownloadBuildLogsRequest, ResponseData = string>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/builds/{buildID}/logs/download')(params, config),
  /**
   * 流式推送应用构建日志
   *
   * @method GET
   * @path /apps/{appID}/builds/{buildID}/logs/stream
   * @tag builds
   * @param appID path string required 应用 ID
   * @param buildID path string required 蓝盾构建 ID
   * @response 200 string SSE event stream
   * @response 400 GinErrorOutput Bad Request
   */
  streamBuildLogs: async <Request extends StreamBuildLogsRequest = StreamBuildLogsRequest, ResponseData = string>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/builds/{buildID}/logs/stream')(params, config),
  /**
   * 获取应用推荐的镜像 Tag
   *
   * @method GET
   * @path /apps/{appID}/recommended-image-tag
   * @tag builds
   * @param appID path string required 应用 ID
   * @param buildConfigID query string 构建配置 ID（留空使用应用默认配置）
   * @param revisionType query string 代码来源类型 branch / tag / commit（仅 custom 类型使用）
   * @param revision query string 分支名 / Tag 名 / CommitID（仅 custom 类型使用）
   * @param branch query string 兼容字段：按分支检出，revision 为空时生效
   * @response 200 GetRecommendedImageTagOutput OK
   * @response 400 GinErrorOutput Bad Request
   * @response 404 GinErrorOutput Not Found
   * @response 500 GinErrorOutput Internal Server Error
   */
  getRecommendedImageTag: async <Request extends GetRecommendedImageTagRequest = GetRecommendedImageTagRequest, ResponseData = string>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/recommended-image-tag')(params, config),
};
