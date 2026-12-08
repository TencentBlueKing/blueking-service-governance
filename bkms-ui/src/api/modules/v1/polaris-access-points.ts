/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// Swagger：bkms-server Gin API 1.0
// BasePath：/v1
import type { Config } from '~/api/interceptors';
import type { NoInfer } from '~/api/ts-helpers';
import { v1Fetch } from '~/api/clients';
import type { ListPolarisAccessPointsRequest, AccessPointOutput, CreatePolarisAccessPointRequest, TestPolarisAccessPointConnectivityRequest, ConnectivityTestOutput, DeletePolarisAccessPointRequest, EmptyResponse, UpdatePolarisAccessPointRequest, ReplacePolarisAccessPointClustersRequest, AccessPointClustersOutput, ListPolarisAccessPointNamespacesRequest, ListPolarisClustersRequest, PolarisClusterOutput, BindPolarisClusterRequest, PolarisClusterBindOutput, ListPolarisOperatorValuesRequest, PolarisOperatorValuesListOutput } from '~/@types/v1/polaris-access-points';

export const PolarisAccessPointsService = {
  /**
   * 获取空间的北极星接入点列表
   *
   * 允许空间自建接入点时返回空间自建接入点
   *
   * @method GET
   * @path /workspaces/{workspaceID}/polaris-access-points
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @response 200 AccessPointListResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPolarisAccessPoints: async <Request extends ListPolarisAccessPointsRequest = ListPolarisAccessPointsRequest, ResponseData = AccessPointOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/polaris-access-points')(params, config),
  /**
   * 创建北极星接入点
   *
   * 保存前服务端重新执行连通测试，失败时拒绝；Token 选填，加密存储。
   *
   * @method POST
   * @path /workspaces/{workspaceID}/polaris-access-points
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @param body body AccessPointCreateInput required 接入点
   * @response 200 AccessPointResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  createPolarisAccessPoint: async <Request extends CreatePolarisAccessPointRequest = CreatePolarisAccessPointRequest, ResponseData = AccessPointOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/polaris-access-points')(params, config),
  /**
   * 测试北极星接入点连通性
   *
   * 依次检查网络、鉴权开关、Token，返回失败的原因与北极星上的命名空间，整体 10 秒超时。
   * 传入已有接入点 ID 时记录本次结果；此时 token 缺省时使用已保存的 Token，显式传空字符串表示不带 Token
   *
   * @method POST
   * @path /workspaces/{workspaceID}/polaris-access-points/connectivity-test
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @param body body ConnectivityTestInput required 接入地址
   * @response 200 ConnectivityTestResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  testPolarisAccessPointConnectivity: async <Request extends TestPolarisAccessPointConnectivityRequest = TestPolarisAccessPointConnectivityRequest, ResponseData = ConnectivityTestOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/workspaces/{workspaceID}/polaris-access-points/connectivity-test')(params, config),
  /**
   * 删除北极星接入点
   *
   * 接入点仍绑定集群，或仍有北极星配置固定使用它时拒绝删除
   *
   * @method DELETE
   * @path /workspaces/{workspaceID}/polaris-access-points/{accessPointID}
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @param accessPointID path string required 接入点 ID
   * @response 200 EmptyResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  deletePolarisAccessPoint: async <Request extends DeletePolarisAccessPointRequest = DeletePolarisAccessPointRequest, ResponseData = EmptyResponse>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/workspaces/{workspaceID}/polaris-access-points/{accessPointID}')(params, config),
  /**
   * 更新北极星接入点
   *
   * 字段缺省表示不修改；客户端地址或 Token 变化时重新执行连通测试，失败时拒绝保存。
   * 接入点被北极星配置使用时仍允许修改地址，集群组件会显示为需要更新。
   * 不修改绑定的集群，绑定集群使用 PUT .../polaris-access-points/{accessPointID}/clusters
   *
   * @method PATCH
   * @path /workspaces/{workspaceID}/polaris-access-points/{accessPointID}
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @param accessPointID path string required 接入点 ID
   * @param body body AccessPointUpdateInput required 待修改的字段
   * @response 200 AccessPointResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  updatePolarisAccessPoint: async <Request extends UpdatePolarisAccessPointRequest = UpdatePolarisAccessPointRequest, ResponseData = AccessPointOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.patch<Request, ResponseData>('/workspaces/{workspaceID}/polaris-access-points/{accessPointID}')(params, config),
  /**
   * 替换北极星接入点绑定的集群
   *
   * 全量替换接入点绑定的集群，传空数组表示解除全部绑定；集群须为空间 BCS 项目下的集群（含共享集群），开启空间集群 Token 时还须已接入空间；已绑定其他接入点的集群会被换绑。
   * 待解绑或换绑的集群上有环境正被北极星配置使用时拒绝修改（详情码 POLARIS_CLUSTER_IN_USE），全部校验通过后才写入
   *
   * @method PUT
   * @path /workspaces/{workspaceID}/polaris-access-points/{accessPointID}/clusters
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @param accessPointID path string required 接入点 ID
   * @param body body AccessPointClustersInput required 绑定的集群
   * @response 200 AccessPointClustersResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  replacePolarisAccessPointClusters: async <Request extends ReplacePolarisAccessPointClustersRequest = ReplacePolarisAccessPointClustersRequest, ResponseData = AccessPointClustersOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/workspaces/{workspaceID}/polaris-access-points/{accessPointID}/clusters')(params, config),
  /**
   * 获取北极星接入点的命名空间
   *
   * 实时读取空间自建接入点上的北极星命名空间，并过滤系统命名空间 Polaris
   *
   * @method GET
   * @path /workspaces/{workspaceID}/polaris-access-points/{accessPointID}/namespaces
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @param accessPointID path string required 接入点 ID
   * @response 200 NamespacesResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPolarisAccessPointNamespaces: async <Request extends ListPolarisAccessPointNamespacesRequest = ListPolarisAccessPointNamespacesRequest, ResponseData = string[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/polaris-access-points/{accessPointID}/namespaces')(params, config),
  /**
   * 获取北极星集群绑定视图
   *
   * 候选集群为空间 BCS 项目下的全部集群，含共享集群和没有环境的集群，开启空间集群 Token 时只含已接入空间的集群。
   * 有环境的集群排在前面，每组内按集群 ID 排序。
   * 共享集群可以绑定接入点，但集群上的组件由平台维护，空间不能安装，前端按 isShared 隐藏安装入口。
   * envs 含特性环境；inUse 为 true 表示集群上有环境被北极星配置使用，不能解绑或换绑
   *
   * @method GET
   * @path /workspaces/{workspaceID}/polaris-clusters
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @response 200 PolarisClusterListResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPolarisClusters: async <Request extends ListPolarisClustersRequest = ListPolarisClustersRequest, ResponseData = PolarisClusterOutput[]>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/polaris-clusters')(params, config),
  /**
   * 绑定集群的北极星接入点
   *
   * 集群须为空间 BCS 项目下的集群（含共享集群），开启空间集群 Token 时还须已接入空间；已绑定其他接入点时换绑，accessPointID 传空字符串表示解绑。
   * 换绑或解绑时，集群上有环境正被北极星配置使用则拒绝（详情码 POLARIS_CLUSTER_IN_USE）；返回变更后集群绑定的接入点 ID
   *
   * @method PUT
   * @path /workspaces/{workspaceID}/polaris-clusters/{clusterID}
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @param clusterID path string required 集群 ID
   * @param body body PolarisClusterBindInput required 绑定的接入点
   * @response 200 PolarisClusterBindResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  bindPolarisCluster: async <Request extends BindPolarisClusterRequest = BindPolarisClusterRequest, ResponseData = PolarisClusterBindOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/workspaces/{workspaceID}/polaris-clusters/{clusterID}')(params, config),
  /**
   * 获取北极星组件的期望 values
   *
   * 返回已绑定接入点的集群上由接入点推导出的北极星相关 values，按集群 ID 排序。
   * 共享集群上的组件由平台维护，开启空间集群 Token 时未接入空间的集群也不能安装组件，均不在结果中。
   * 不读取集群内的 release，也不返回安装状态。
   * values 只含 args[name=polaris_api_type]、env 中的北极星地址、鉴权方式与集群、BCS 项目标识，
   * 以及 authProxy.bcsPolarisPlatformID，不含 Token。
   * 安装或更新时以集群插件接口返回的 currentValues 为基础覆盖这些键（args 按 name 合并），
   * 再调用集群插件安装接口
   *
   * @method GET
   * @path /workspaces/{workspaceID}/polaris-operator-values
   * @tag polaris-access-points
   * @param workspaceID path string required 工作空间 ID
   * @param accessPointID query string 只返回绑定到该接入点的集群
   * @response 200 PolarisOperatorValuesListResponse OK
   * @response 400 GinErrorOutput Bad Request
   */
  listPolarisOperatorValues: async <Request extends ListPolarisOperatorValuesRequest = ListPolarisOperatorValuesRequest, ResponseData = PolarisOperatorValuesListOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/workspaces/{workspaceID}/polaris-operator-values')(params, config),
};
