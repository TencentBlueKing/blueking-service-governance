/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// Swagger：bkms-server Gin API 1.0
// BasePath：/v1
import type { Config } from '~/api/interceptors';
import type { NoInfer } from '~/api/ts-helpers';
import { v1Fetch } from '~/api/clients';
import type { CheckCrossEnvDeployRequest, CrossEnvDeployCheckOutputObj, CreateCrossEnvDeployRequest, CrossEnvDeployOutputObj, GetBatchReleaseProgressRequest, BatchReleaseProgressOutputObj, OperateBatchReleaseRequest, EmptyOutput, ListBKMSAppDeployRecordsRequest, PaginatedAppModelDeployRecordsOutputObjs, CreateBKMSAppDeployRequest, DeleteBKMSAppDeployRequest, GetLatestBKMSAppDeployStatusRequest, LatestDeployStatus, PreCheckBKMSAppDeployRequest, DeployPreCheckOutput, ListBKMSAppResourceSnapshotsRequest, PaginatedAppModelResourceSnapshotsOutputObjs, GetBKMSAppResourceSnapshotRequest, GetAppModelResourceSnapshotOutput, ListHelmDeployRecordsRequest, PaginatedHelmDeployRecordOutputObjs, CreateHelmDeployRequest, PreviewHelmDeployRequest, PreviewHelmDeployOutput, RollbackHelmDeployRequest, DeleteHelmDeployRequest, PreviewRollbackHelmDeployRequest, ListTafDeployRecordsRequest, CreateTafDeployRequest, DeleteTafDeployRequest, GetLatestTafDeployStatusRequest, PreCheckTafDeployRequest, ListTafResourceSnapshotsRequest, GetTafResourceSnapshotRequest, ListTrpcDeployRecordsRequest, CreateTrpcDeployRequest, DeleteTrpcDeployRequest, GetLatestTrpcDeployStatusRequest, PreCheckTrpcDeployRequest, ListTrpcResourceSnapshotsRequest, GetTrpcResourceSnapshotRequest } from '~/@types/v1/deploy';

export const DeployService = {
  /**
   * 跨环境部署预检查
   *
   * 逐环境执行与跨环境部署下发前相同的校验，返回各环境能否按指定更新方式部署及原因；只读，不创建部署记录。
   * 参数不合法、应用不存在、无应用查看权限、非 AppModel 应用时整个请求失败；
   * 单个环境不可部署只记入该环境结果的 error，错误码与跨环境部署一致，HTTP 状态码仍为 200。
   * 生产环境镜像晋级、集群组件、资源下发等只在下发时校验，预检查通过不代表一定下发成功。
   *
   * @method POST
   * @path /apps/{appID}/cross-env-deploy-checks
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param body body CheckCrossEnvDeployInput required 跨环境部署预检查请求
   * @response 200 CheckCrossEnvDeployOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  checkCrossEnvDeploy: async <Request extends CheckCrossEnvDeployRequest = CheckCrossEnvDeployRequest, ResponseData = CrossEnvDeployCheckOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/cross-env-deploy-checks')(params, config),
  /**
   * 跨环境部署
   *
   * 一次对 AppModel 应用的多个环境下发部署，按请求顺序逐环境返回结果。
   * 参数不合法、应用不存在、无应用查看权限、非 AppModel 应用时整个请求失败；
   * 单个环境校验或下发失败只记入该环境结果的 error，HTTP 状态码仍为 200。
   *
   * @method POST
   * @path /apps/{appID}/cross-env-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param body body CreateCrossEnvDeployInput required 跨环境部署请求
   * @response 200 CreateCrossEnvDeployOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  createCrossEnvDeploy: async <Request extends CreateCrossEnvDeployRequest = CreateCrossEnvDeployRequest, ResponseData = CrossEnvDeployOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/cross-env-deploys')(params, config),
  /**
   * 获取分批发布进度
   *
   * 返回环境 / 泳道最新部署记录的分批发布进度
   * 没有部署记录或最新记录不是分批发布时 data 为 null
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/batch-release
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 GetBatchReleaseProgressOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getBatchReleaseProgress: async <Request extends GetBatchReleaseProgressRequest = GetBatchReleaseProgressRequest, ResponseData = BatchReleaseProgressOutputObj>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/batch-release')(params, config),
  /**
   * 分批发布手动操作
   *
   * 对环境 / 泳道最新部署记录对应的进行中分批发布执行继续、暂停、回退上一批、跳过剩余批次或回滚，
   * 权限同部署。前置条件按集群中 Rollout 的实时状态校验；不满足前置条件、或没有进行中的分批发布时返回 400；
   * 再次部署正在切换 Rollout（集群中的 Rollout 不属于最新部署记录）、或读取 Rollout 后它又被修改时返回 409，
   * 刷新状态后重试即可
   *
   * @method POST
   * @path /apps/{appID}/envs/{envName}/batch-release/operations
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param body body OperateBatchReleaseInput required 分批发布手动操作请求
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  operateBatchRelease: async <Request extends OperateBatchReleaseRequest = OperateBatchReleaseRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/envs/{envName}/batch-release/operations')(params, config),
  /**
   * 获取 bkmsApp 应用部署记录列表
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/bkmsapp-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @param keyword query string 搜索关键字
   * @param page query number required 分页页码（从 1 开始）
   * @param pageSize query number required 分页大小
   * @response 200 ListAppModelDeployRecordsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listBKMSAppDeployRecords: async <Request extends ListBKMSAppDeployRecordsRequest = ListBKMSAppDeployRecordsRequest, ResponseData = PaginatedAppModelDeployRecordsOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/bkmsapp-deploys')(params, config),
  /**
   * 创建 bkmsApp 应用部署
   *
   * @method POST
   * @path /apps/{appID}/envs/{envName}/bkmsapp-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param body body CreateAppModelDeployInput required 创建部署请求
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  createBKMSAppDeploy: async <Request extends CreateBKMSAppDeployRequest = CreateBKMSAppDeployRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/envs/{envName}/bkmsapp-deploys')(params, config),
  /**
   * 删除 bkmsApp 应用部署（下架当前环境最新版本）
   *
   * @method DELETE
   * @path /apps/{appID}/envs/{envName}/bkmsapp-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  deleteBKMSAppDeploy: async <Request extends DeleteBKMSAppDeployRequest = DeleteBKMSAppDeployRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/apps/{appID}/envs/{envName}/bkmsapp-deploys')(params, config),
  /**
   * 获取 bkmsApp 应用最新一次部署的状态
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/bkmsapp-deploys/latest-status
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 GetLatestAppModelDeployStatusOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getLatestBKMSAppDeployStatus: async <Request extends GetLatestBKMSAppDeployStatusRequest = GetLatestBKMSAppDeployStatusRequest, ResponseData = LatestDeployStatus>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/bkmsapp-deploys/latest-status')(params, config),
  /**
   * bkmsApp 应用部署前检查
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/bkmsapp-deploys/precheck
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @response 200 DeployPreCheckOutput OK
   * @response 400 GinErrorOutput Bad Request
   * @response 404 GinErrorOutput Not Found
   */
  preCheckBKMSAppDeploy: async <Request extends PreCheckBKMSAppDeployRequest = PreCheckBKMSAppDeployRequest, ResponseData = DeployPreCheckOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/bkmsapp-deploys/precheck')(params, config),
  /**
   * 获取 bkmsApp 应用资源快照列表
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/bkmsapp-deploys/{deployID}/resource-snapshots
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 部署记录 ID
   * @param page query number required 分页页码（从 1 开始）
   * @param pageSize query number required 分页大小
   * @response 200 ListAppModelResourceSnapshotsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listBKMSAppResourceSnapshots: async <Request extends ListBKMSAppResourceSnapshotsRequest = ListBKMSAppResourceSnapshotsRequest, ResponseData = PaginatedAppModelResourceSnapshotsOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/bkmsapp-deploys/{deployID}/resource-snapshots')(params, config),
  /**
   * 获取 bkmsApp 应用部署记录下某个资源的快照详情（具体 k8s 资源的 Manifest 等）
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/bkmsapp-deploys/{deployID}/resource-snapshots/{snapshotID}
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 部署记录 ID
   * @param snapshotID path string required 资源清单快照 ID
   * @response 200 GetAppModelResourceSnapshotOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getBKMSAppResourceSnapshot: async <Request extends GetBKMSAppResourceSnapshotRequest = GetBKMSAppResourceSnapshotRequest, ResponseData = GetAppModelResourceSnapshotOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/bkmsapp-deploys/{deployID}/resource-snapshots/{snapshotID}')(params, config),
  /**
   * 获取 Helm 应用部署记录列表
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/helm-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @param keyword query string 搜索关键字
   * @param page query number required 分页页码（从 1 开始）
   * @param pageSize query number required 分页大小
   * @response 200 ListHelmDeployRecordsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listHelmDeployRecords: async <Request extends ListHelmDeployRecordsRequest = ListHelmDeployRecordsRequest, ResponseData = PaginatedHelmDeployRecordOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/helm-deploys')(params, config),
  /**
   * 部署 Helm 应用
   *
   * @method POST
   * @path /apps/{appID}/envs/{envName}/helm-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param body body CreateHelmDeployInput required 部署 Helm 应用请求
   * @response 201 EmptyOutput Created
   * @response 400 GinErrorOutput Bad Request
   */
  createHelmDeploy: async <Request extends CreateHelmDeployRequest = CreateHelmDeployRequest, ResponseData = unknown>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/envs/{envName}/helm-deploys')(params, config),
  /**
   * 部署 Helm 应用预览
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/helm-deploys/preview
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param imageTag query string required 目标镜像 TAG
   * @param chartVersion query string required 指定的部署的 Chart 版本
   * @param valuesFileID query string required 部署使用的 ValuesFile ID
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 PreviewHelmDeployOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  previewHelmDeploy: async <Request extends PreviewHelmDeployRequest = PreviewHelmDeployRequest, ResponseData = PreviewHelmDeployOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/helm-deploys/preview')(params, config),
  /**
   * Helm 回滚到指定的部署版本
   *
   * @method PUT
   * @path /apps/{appID}/envs/{envName}/helm-deploys/{deployID}
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 部署记录 ID
   * @param body body RollbackHelmDeployInput Helm 回滚请求
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  rollbackHelmDeploy: async <Request extends RollbackHelmDeployRequest = RollbackHelmDeployRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.put<Request, ResponseData>('/apps/{appID}/envs/{envName}/helm-deploys/{deployID}')(params, config),
  /**
   * 删除 Helm 应用部署
   *
   * @method DELETE
   * @path /apps/{appID}/envs/{envName}/helm-deploys/{deployID}
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 部署记录 ID
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  deleteHelmDeploy: async <Request extends DeleteHelmDeployRequest = DeleteHelmDeployRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/apps/{appID}/envs/{envName}/helm-deploys/{deployID}')(params, config),
  /**
   * Helm 部署版本回滚预览
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/helm-deploys/{deployID}/preview
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 准备回滚到的记录 ID
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 PreviewHelmDeployOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  previewRollbackHelmDeploy: async <Request extends PreviewRollbackHelmDeployRequest = PreviewRollbackHelmDeployRequest, ResponseData = PreviewHelmDeployOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/helm-deploys/{deployID}/preview')(params, config),
  /**
   * 获取 TAF 应用部署记录列表
   *
   * 已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/taf-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @param keyword query string 搜索关键字
   * @param page query number required 分页页码（从 1 开始）
   * @param pageSize query number required 分页大小
   * @response 200 ListAppModelDeployRecordsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listTafDeployRecords: async <Request extends ListTafDeployRecordsRequest = ListTafDeployRecordsRequest, ResponseData = PaginatedAppModelDeployRecordsOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/taf-deploys')(params, config),
  /**
   * 创建 TAF 应用部署
   *
   * 已废弃，请改用 POST /apps/{appID}/envs/{envName}/bkmsapp-deploys
   *
   * @method POST
   * @path /apps/{appID}/envs/{envName}/taf-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param body body CreateAppModelDeployInput required 创建 TAF 部署请求
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  createTafDeploy: async <Request extends CreateTafDeployRequest = CreateTafDeployRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/envs/{envName}/taf-deploys')(params, config),
  /**
   * 删除 TAF 应用部署（下架当前环境最新版本）
   *
   * 已废弃，请改用 DELETE /apps/{appID}/envs/{envName}/bkmsapp-deploys
   *
   * @method DELETE
   * @path /apps/{appID}/envs/{envName}/taf-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  deleteTafDeploy: async <Request extends DeleteTafDeployRequest = DeleteTafDeployRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/apps/{appID}/envs/{envName}/taf-deploys')(params, config),
  /**
   * 获取 TAF 应用最新一次部署的状态
   *
   * 已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/latest-status
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/taf-deploys/latest-status
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 GetLatestAppModelDeployStatusOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getLatestTafDeployStatus: async <Request extends GetLatestTafDeployStatusRequest = GetLatestTafDeployStatusRequest, ResponseData = LatestDeployStatus>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/taf-deploys/latest-status')(params, config),
  /**
   * TAF 部署前检查
   *
   * 已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/precheck
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/taf-deploys/precheck
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @response 200 DeployPreCheckOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  preCheckTafDeploy: async <Request extends PreCheckTafDeployRequest = PreCheckTafDeployRequest, ResponseData = DeployPreCheckOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/taf-deploys/precheck')(params, config),
  /**
   * 获取 TAF 应用资源快照列表
   *
   * 已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/{deployID}/resource-snapshots
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/taf-deploys/{deployID}/resource-snapshots
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 部署记录 ID
   * @param page query number required 分页页码（从 1 开始）
   * @param pageSize query number required 分页大小
   * @response 200 ListAppModelResourceSnapshotsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listTafResourceSnapshots: async <Request extends ListTafResourceSnapshotsRequest = ListTafResourceSnapshotsRequest, ResponseData = PaginatedAppModelResourceSnapshotsOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/taf-deploys/{deployID}/resource-snapshots')(params, config),
  /**
   * 获取 TAF 类型应用部署记录下某个资源的快照详情（具体 k8s 资源的 Manifest 等）
   *
   * 已废弃，请改用 bkmsapp-deploys 对应路径的资源快照详情接口
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/taf-deploys/{deployID}/resource-snapshots/{snapshotID}
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 部署记录 ID
   * @param snapshotID path string required 资源清单快照 ID
   * @response 200 GetAppModelResourceSnapshotOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getTafResourceSnapshot: async <Request extends GetTafResourceSnapshotRequest = GetTafResourceSnapshotRequest, ResponseData = GetAppModelResourceSnapshotOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/taf-deploys/{deployID}/resource-snapshots/{snapshotID}')(params, config),
  /**
   * 获取 Trpc 应用部署记录列表
   *
   * 已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/trpc-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @param keyword query string 搜索关键字
   * @param page query number required 分页页码（从 1 开始）
   * @param pageSize query number required 分页大小
   * @response 200 ListAppModelDeployRecordsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listTrpcDeployRecords: async <Request extends ListTrpcDeployRecordsRequest = ListTrpcDeployRecordsRequest, ResponseData = PaginatedAppModelDeployRecordsOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/trpc-deploys')(params, config),
  /**
   * 创建 Trpc 应用部署
   *
   * 已废弃，请改用 POST /apps/{appID}/envs/{envName}/bkmsapp-deploys
   *
   * @method POST
   * @path /apps/{appID}/envs/{envName}/trpc-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param body body CreateAppModelDeployInput required 创建 Trpc 部署请求
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  createTrpcDeploy: async <Request extends CreateTrpcDeployRequest = CreateTrpcDeployRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.post<Request, ResponseData>('/apps/{appID}/envs/{envName}/trpc-deploys')(params, config),
  /**
   * 删除 Trpc 应用部署（下架当前环境最新版本）
   *
   * 已废弃，请改用 DELETE /apps/{appID}/envs/{envName}/bkmsapp-deploys
   *
   * @method DELETE
   * @path /apps/{appID}/envs/{envName}/trpc-deploys
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 EmptyOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  deleteTrpcDeploy: async <Request extends DeleteTrpcDeployRequest = DeleteTrpcDeployRequest, ResponseData = EmptyOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.delete<Request, ResponseData>('/apps/{appID}/envs/{envName}/trpc-deploys')(params, config),
  /**
   * 获取 Trpc 应用最新一次部署的状态
   *
   * 已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/latest-status
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/trpc-deploys/latest-status
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param trafficLaneName query string 部署的泳道名称（空字符串表示不使用泳道）
   * @response 200 GetLatestAppModelDeployStatusOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getLatestTrpcDeployStatus: async <Request extends GetLatestTrpcDeployStatusRequest = GetLatestTrpcDeployStatusRequest, ResponseData = LatestDeployStatus>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/trpc-deploys/latest-status')(params, config),
  /**
   * Trpc 部署前检查
   *
   * 已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/precheck
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/trpc-deploys/precheck
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @response 200 DeployPreCheckOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  preCheckTrpcDeploy: async <Request extends PreCheckTrpcDeployRequest = PreCheckTrpcDeployRequest, ResponseData = DeployPreCheckOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/trpc-deploys/precheck')(params, config),
  /**
   * 获取 Trpc 应用资源快照列表
   *
   * 已废弃，请改用 GET /apps/{appID}/envs/{envName}/bkmsapp-deploys/{deployID}/resource-snapshots
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/trpc-deploys/{deployID}/resource-snapshots
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 部署记录 ID
   * @param page query number required 分页页码（从 1 开始）
   * @param pageSize query number required 分页大小
   * @response 200 ListAppModelResourceSnapshotsOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  listTrpcResourceSnapshots: async <Request extends ListTrpcResourceSnapshotsRequest = ListTrpcResourceSnapshotsRequest, ResponseData = PaginatedAppModelResourceSnapshotsOutputObjs>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/trpc-deploys/{deployID}/resource-snapshots')(params, config),
  /**
   * 获取 Trpc 类型应用部署记录下某个资源的快照详情（具体 k8s 资源的 Manifest 等）
   *
   * 已废弃，请改用 bkmsapp-deploys 对应路径的资源快照详情接口
   *
   * @method GET
   * @path /apps/{appID}/envs/{envName}/trpc-deploys/{deployID}/resource-snapshots/{snapshotID}
   * @tag deploy
   * @param appID path string required 应用 ID
   * @param envName path string required 部署环境名称
   * @param deployID path string required 部署记录 ID
   * @param snapshotID path string required 资源清单快照 ID
   * @response 200 GetAppModelResourceSnapshotOutput OK
   * @response 400 GinErrorOutput Bad Request
   */
  getTrpcResourceSnapshot: async <Request extends GetTrpcResourceSnapshotRequest = GetTrpcResourceSnapshotRequest, ResponseData = GetAppModelResourceSnapshotOutput>(
    params?: NoInfer<Request>,
    config?: Config,
  ) => await v1Fetch.get<Request, ResponseData>('/apps/{appID}/envs/{envName}/trpc-deploys/{deployID}/resource-snapshots/{snapshotID}')(params, config),
};
