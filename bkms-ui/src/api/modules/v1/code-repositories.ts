/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// Swagger：bkms-server Gin API 1.0
// BasePath：/v1
import type { Config } from '~/api/interceptors';
import type { NoInfer } from '~/api/ts-helpers';
import { v1Fetch } from '~/api/clients';
import type {
  ListSourceProvidersRequest,
  SourceProviderOutput,
  ListCodeRepositoriesRequest,
  ListCodeRepositoriesData,
  TestCodeRepositoryConnectivityRequest,
  EmptyOutput,
  ListCodeRepositoryRefsRequest,
  RefOutput,
} from '~/@types/v1/code-repositories';

export const CodeRepositoriesService = {
  /**
   * 列出已启用的代码源
   *
   * 返回平台已启用的代码源，按配置中的顺序
   *
   * @method GET
   * @path /code-repositories/source-providers
   * @tag code-repositories
   * @response 200 ListSourceProvidersOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listSourceProviders: async <
    Request extends ListSourceProvidersRequest = ListSourceProvidersRequest,
    ResponseData = SourceProviderOutput[],
  >(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/code-repositories/source-providers')(params, config),
  /**
   * 列出已登记的代码库
   *
   * 返回工作空间已登记的代码库及其蓝盾登记信息，不返回密码
   *
   * @method GET
   * @path /workspaces/{workspaceID}/code-repositories
   * @tag code-repositories
   * @param workspaceID path string required 工作空间 ID
   * @param keyword query string 别名或地址关键字，忽略大小写
   * @param page query number required 页码，最小为 1
   * @param pageSize query number required 每页数量，可选值: 5, 10, 20, 50, 100
   * @response 200 ListCodeRepositoriesOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listCodeRepositories: async <
    Request extends ListCodeRepositoriesRequest = ListCodeRepositoriesRequest,
    ResponseData = ListCodeRepositoriesData,
  >(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/code-repositories')(params, config),
  /**
   * 测试代码库连通性
   *
   * 校验能否访问仓库，不保存代码库；仅支持 bare_git 代码源
   *
   * @method POST
   * @path /workspaces/{workspaceID}/code-repositories/connectivity-test
   * @tag code-repositories
   * @param workspaceID path string required 工作空间 ID
   * @param body body ConnectivityTestInput required 代码库配置
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  testCodeRepositoryConnectivity: async <
    Request extends TestCodeRepositoryConnectivityRequest = TestCodeRepositoryConnectivityRequest,
    ResponseData = EmptyOutput,
  >(
    params?: NoInfer<Request>,
    config?: Config,
  ) =>
    await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/code-repositories/connectivity-test')(
      params,
      config,
    ),
  /**
   * 查询代码库分支或 Tag
   *
   * 查询未保存代码库的分支或 Tag，仅支持 bare_git 代码源；已保存的使用 bkci-repositories/branches、tags
   *
   * @method POST
   * @path /workspaces/{workspaceID}/code-repositories/refs
   * @tag code-repositories
   * @param workspaceID path string required 工作空间 ID
   * @param body body ListRefsInput required 代码库配置与查询条件
   * @response 200 ListRefsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listCodeRepositoryRefs: async <
    Request extends ListCodeRepositoryRefsRequest = ListCodeRepositoryRefsRequest,
    ResponseData = RefOutput[],
  >(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/code-repositories/refs')(params, config),
};
