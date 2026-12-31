/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// Swagger：bkms-server Gin API 1.0
// BasePath：/v1
import type { Config } from '~/api/interceptors';
import type { NoInfer } from '~/api/ts-helpers';
import { v1Fetch } from '~/api/clients';
import type { ListClusterCandidatesRequest, ClusterCandidateOutput, ListWorkspaceClustersRequest, WorkspaceClusterOutput, RegisterClustersRequest, RemoveWorkspaceClusterRequest, ClusterEmptyResponse, GetWorkspaceClusterCapacityRequest, ClusterCapacityOutput, SwitchClusterTokenRequest } from '~/@types/v1/workspace-clusters';

export const WorkspaceClustersService = {
  /**
   * 获取可接入的集群
   *
   * 返回空间关联的 BCS 项目下的全部 k8s 集群（含共享集群），并标记是否已接入；
   * 空间未关联 BCS 项目时返回空列表
   *
   * @method GET
   * @path /workspaces/{workspaceID}/cluster-candidates
   * @tag workspace-clusters
   * @param workspaceID path string required 工作空间 ID
   * @response 200 ClusterCandidateListResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listClusterCandidates: async <Request extends ListClusterCandidatesRequest = ListClusterCandidatesRequest, ResponseData = ClusterCandidateOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/cluster-candidates')(params, config),
  /**
   * 获取已接入的集群
   *
   * 按接入时间排序，包含使用的 Token、使用该集群的环境（含特性环境，按创建时间排序）与权限检测状态。
   * tokenID 可选，只返回使用该 Token 的集群
   *
   * @method GET
   * @path /workspaces/{workspaceID}/clusters
   * @tag workspace-clusters
   * @param workspaceID path string required 工作空间 ID
   * @param tokenID query string 只返回使用该 Token 的集群
   * @response 200 WorkspaceClusterListResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listWorkspaceClusters: async <Request extends ListWorkspaceClustersRequest = ListWorkspaceClustersRequest, ResponseData = WorkspaceClusterOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/clusters')(params, config),
  /**
   * 接入集群
   *
   * 集群须属于空间关联的 BCS 项目，可以是共享集群；已接入的集群返回 ALREADY_EXISTS。
   * tokenID 与 token 必须且只能填一个：tokenID 为已有 Token，token 为新 Token（与已有 Token 相同时复用）
   *
   * @method POST
   * @path /workspaces/{workspaceID}/clusters
   * @tag workspace-clusters
   * @param workspaceID path string required 工作空间 ID
   * @param body body WorkspaceClusterCreateInput required 待接入的集群与 Token
   * @response 200 WorkspaceClusterListResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  registerClusters: async <Request extends RegisterClustersRequest = RegisterClustersRequest, ResponseData = WorkspaceClusterOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/clusters')(params, config),
  /**
   * 移除集群
   *
   * 移除后新建环境时不能再选择这个集群。集群仍被环境（含特性环境）使用或绑定了北极星接入点时拒绝移除
   * （详情码 WORKSPACE_CLUSTER_IN_USE，extras.envs 列出环境，extras.polarisBound 表示是否绑定了北极星接入点）
   *
   * @method DELETE
   * @path /workspaces/{workspaceID}/clusters/{clusterID}
   * @tag workspace-clusters
   * @param workspaceID path string required 工作空间 ID
   * @param clusterID path string required 集群 ID
   * @response 200 ClusterEmptyResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  removeWorkspaceCluster: async <Request extends RemoveWorkspaceClusterRequest = RemoveWorkspaceClusterRequest, ResponseData = ClusterEmptyResponse>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/workspaces/{workspaceID}/clusters/{clusterID}')(params, config),
  /**
   * 获取空间下指定集群的资源使用情况
   *
   * 返回集群的 CPU、内存（总量 / Requests 装箱量 / 实际使用量）与 Service IP 使用情况，及本空间绑定该集群的环境列表
   *
   * @method GET
   * @path /workspaces/{workspaceID}/clusters/{clusterID}/capacity
   * @tag workspace-clusters
   * @param workspaceID path string required 工作空间 ID
   * @param clusterID path string required 集群 ID
   * @response 200 ClusterCapacityResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  getWorkspaceClusterCapacity: async <Request extends GetWorkspaceClusterCapacityRequest = GetWorkspaceClusterCapacityRequest, ResponseData = ClusterCapacityOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/clusters/{clusterID}/capacity')(params, config),
  /**
   * 更换集群使用的 Token
   *
   * tokenID 与 token 必须且只能填一个：tokenID 为已有 Token，token 为新 Token（与已有 Token 相同时复用）
   *
   * @method PUT
   * @path /workspaces/{workspaceID}/clusters/{clusterID}/token
   * @tag workspace-clusters
   * @param workspaceID path string required 工作空间 ID
   * @param clusterID path string required 集群 ID
   * @param body body TokenRefInput required 新的 Token
   * @response 200 WorkspaceClusterResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  switchClusterToken: async <Request extends SwitchClusterTokenRequest = SwitchClusterTokenRequest, ResponseData = WorkspaceClusterOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/workspaces/{workspaceID}/clusters/{clusterID}/token')(params, config),
};
