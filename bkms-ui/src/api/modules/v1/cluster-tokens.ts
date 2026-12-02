/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// Swagger：bkms-server Gin API 1.0
// BasePath：/v1
import type { Config } from '~/api/interceptors';
import type { NoInfer } from '~/api/ts-helpers';
import { v1Fetch } from '~/api/clients';
import type { ListClusterTokensRequest, ClusterTokenOutput, CreateClusterTokenRequest, ReplaceClusterTokenRequest, DeleteClusterTokenRequest, ClusterEmptyResponse, SetDefaultClusterTokenRequest } from '~/@types/v1/cluster-tokens';

export const ClusterTokensService = {
  /**
   * 获取空间的集群 Token 列表
   *
   * 按创建时间排序，只返回脱敏后的 Token 与使用它的集群数量
   *
   * @method GET
   * @path /workspaces/{workspaceID}/cluster-tokens
   * @tag cluster-tokens
   * @param workspaceID path string required 工作空间 ID
   * @response 200 ClusterTokenListResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listClusterTokens: async <Request extends ListClusterTokensRequest = ListClusterTokensRequest, ResponseData = ClusterTokenOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/cluster-tokens')(params, config),
  /**
   * 新建集群 Token
   *
   * Token 加密存储；空间内已有相同 Token 时返回 ALREADY_EXISTS；空间内没有默认 Token 时设为默认
   *
   * @method POST
   * @path /workspaces/{workspaceID}/cluster-tokens
   * @tag cluster-tokens
   * @param workspaceID path string required 工作空间 ID
   * @param body body TokenInput required Token
   * @response 200 ClusterTokenResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  createClusterToken: async <Request extends CreateClusterTokenRequest = CreateClusterTokenRequest, ResponseData = ClusterTokenOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/cluster-tokens')(params, config),
  /**
   * 更换集群 Token
   *
   * 使用该 Token 的集群一并生效；新值与空间内其他 Token 相同时返回 ALREADY_EXISTS
   *
   * @method PUT
   * @path /workspaces/{workspaceID}/cluster-tokens/{tokenID}
   * @tag cluster-tokens
   * @param workspaceID path string required 工作空间 ID
   * @param tokenID path string required Token ID
   * @param body body TokenInput required 新的 Token
   * @response 200 ClusterTokenResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  replaceClusterToken: async <Request extends ReplaceClusterTokenRequest = ReplaceClusterTokenRequest, ResponseData = ClusterTokenOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/workspaces/{workspaceID}/cluster-tokens/{tokenID}')(params, config),
  /**
   * 删除集群 Token
   *
   * 仍有集群使用该 Token 时拒绝删除（详情码 CLUSTER_TOKEN_IN_USE，extras.clusters 列出集群）
   *
   * @method DELETE
   * @path /workspaces/{workspaceID}/cluster-tokens/{tokenID}
   * @tag cluster-tokens
   * @param workspaceID path string required 工作空间 ID
   * @param tokenID path string required Token ID
   * @response 200 ClusterEmptyResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  deleteClusterToken: async <Request extends DeleteClusterTokenRequest = DeleteClusterTokenRequest, ResponseData = ClusterEmptyResponse>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/workspaces/{workspaceID}/cluster-tokens/{tokenID}')(params, config),
  /**
   * 设为默认集群 Token
   *
   * 空间内至多一个默认 Token，原默认 Token 自动取消；并发设置冲突时返回 ABORTED，重试即可
   *
   * @method PUT
   * @path /workspaces/{workspaceID}/cluster-tokens/{tokenID}/default
   * @tag cluster-tokens
   * @param workspaceID path string required 工作空间 ID
   * @param tokenID path string required Token ID
   * @response 200 ClusterTokenResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  setDefaultClusterToken: async <Request extends SetDefaultClusterTokenRequest = SetDefaultClusterTokenRequest, ResponseData = ClusterTokenOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/workspaces/{workspaceID}/cluster-tokens/{tokenID}/default')(params, config),
};
