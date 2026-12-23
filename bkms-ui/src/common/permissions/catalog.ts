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

/** 内置角色编码 */
export const BUILTIN_ROLE = {
  ADMIN: 'admin',
  DEVELOPER: 'developer',
  SRE: 'sre',
  OPERATOR: 'operator',
} as const;

export type IRole = (typeof BUILTIN_ROLE)[keyof typeof BUILTIN_ROLE];

/**
 * GET /apps/{appID}/envs 的权限过滤参数，由后端按当前用户角色并集及环境范围（envScope）过滤：
 * perm=view 返回有查看权限的环境，perm=deploy 进一步要求具备「部署到环境」权限。
 */
export const ENV_LIST = {
  /** 部署总览侧栏里的目标环境选择器：只展示可部署环境，避免选到无部署权限的环境 */
  PERM_DEPLOY: 'deploy',
  /** 部署管理页面的环境下拉（总览、实例、拓扑、事件、历史、特性环境创建等）：只展示可查看环境；无部署权限时的操作 disabled 由前端 getPermission 判断 */
  PERM_VIEW: 'view',
} as const;

/** 仅前端静态展示的「成员与角色管理」权限，不对应后端可授权权限 */
export const ADMIN_ONLY_MEMBER_ROLE_KEY = '__admin_only__.member_role_manage';

/** 权限 key 常量，避免各处以字面量散落维护 */
export const PERMISSION_KEY = {
  SPACE_VIEW: 'space.view',
  SPACE_EDIT: 'space.edit',
  SPACE_DELETE: 'space.delete',
  APP_VIEW: 'app.view',
  APP_CREATE: 'app.create',
  APP_EDIT: 'app.edit',
  APP_DELETE: 'app.delete',
  ENV_VIEW: 'env.view',
  ENV_CREATE: 'env.create',
  ENV_EDIT: 'env.edit',
  ENV_DELETE: 'env.delete',
  ENV_DEPLOY: 'env.deploy',
  APP_OBSERVATION_VIEW: 'app.observation.view',
} as const;

/** 后端始终补齐，权限面板默认勾选且不可取消 */
export const BASE_PERMISSION_KEYS: string[] = [
  PERMISSION_KEY.SPACE_VIEW,
  PERMISSION_KEY.APP_VIEW,
  PERMISSION_KEY.ENV_VIEW,
];

/** 权限目录项：权限 key、展示名、说明，以及各内置角色默认是否拥有该权限 */
export interface PermissionItem {
  admin: boolean;
  description: string;
  developer: boolean;
  /** 仅管理员角色可用，不对应可授予自定义角色的后端权限 */
  isAdminOnly?: boolean;
  key: string;
  operation: string;
  operator: boolean;
  resource: string;
  sre: boolean;
}

/** 外部调用时记得国际化处理 */
export const PERMISSION_LIST: PermissionItem[] = [
  {
    key: PERMISSION_KEY.SPACE_VIEW,
    resource: '空间',
    operation: '查看空间',
    description: '查看空间基本信息、成员管理、空间配置及操作记录',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
  },
  {
    key: PERMISSION_KEY.SPACE_EDIT,
    resource: '空间',
    operation: '编辑空间',
    description:
      '修改空间基本信息、集群管理、发布策略、应用默认配置、私有构建机、框架配置模板、北极星接入点及公共环境变量等空间设置',
    admin: true,
    developer: false,
    sre: false,
    operator: false,
  },
  {
    key: PERMISSION_KEY.SPACE_DELETE,
    resource: '空间',
    operation: '删除空间',
    description: '',
    admin: true,
    developer: false,
    sre: false,
    operator: false,
  },
  {
    key: ADMIN_ONLY_MEMBER_ROLE_KEY,
    resource: '空间',
    operation: '成员与角色管理',
    description: '管理空间成员与自定义角色，仅内置「管理员」角色可用，自定义角色不支持授予',
    admin: true,
    developer: false,
    sre: false,
    operator: false,
    isAdminOnly: true,
  },
  {
    key: PERMISSION_KEY.APP_VIEW,
    resource: '应用',
    operation: '查看应用',
    description: '查看所选范围内的应用列表、实例运行状态、日志、配置、北极星及操作记录',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
  },
  {
    key: PERMISSION_KEY.APP_CREATE,
    resource: '应用',
    operation: '创建应用',
    description: '在当前空间下新建应用',
    admin: true,
    developer: true,
    sre: true,
    operator: false,
  },
  {
    key: PERMISSION_KEY.APP_EDIT,
    resource: '应用',
    operation: '编辑应用',
    description: '修改应用配置（部署配置、配置文件、环境变量）、构建配置、网络访问、组件配置及仪表盘等应用设置',
    admin: true,
    developer: true,
    sre: true,
    operator: false,
  },
  {
    key: PERMISSION_KEY.APP_DELETE,
    resource: '应用',
    operation: '删除应用',
    description: '',
    admin: true,
    developer: true,
    sre: false,
    operator: false,
  },
  {
    key: PERMISSION_KEY.ENV_VIEW,
    resource: '环境',
    operation: '查看环境',
    description: '查看所选范围内的环境列表、基本信息及部署状态',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
  },
  {
    /** 应用和环境的「观测数据」页，嵌入监控 APM。APM 只能按环境授权，不区分应用 */
    key: PERMISSION_KEY.APP_OBSERVATION_VIEW,
    resource: '环境',
    operation: '查看观测数据',
    description: '查看应用与环境「观测数据」页中的监控指标、调用链、日志等可观测数据',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
  },
  {
    key: PERMISSION_KEY.ENV_DEPLOY,
    resource: '环境',
    operation: '部署到环境',
    description: '在所选环境执行部署、回滚、移除部署、扩缩容、灰度、调整权重、编辑北极星、删除实例及创建特性环境等操作',
    admin: true,
    developer: true,
    sre: true,
    operator: false,
  },
  {
    key: PERMISSION_KEY.ENV_CREATE,
    resource: '环境',
    operation: '创建环境',
    description: '在所选生效环境范围内新建标准环境（特性环境只需对应环境的「部署到环境」权限即可创建）',
    admin: true,
    developer: false,
    sre: true,
    operator: false,
  },
  {
    key: PERMISSION_KEY.ENV_EDIT,
    resource: '环境',
    operation: '编辑环境',
    description: '修改所选环境的基本信息、环境配置（环境变量）及集群组件配置',
    admin: true,
    developer: false,
    sre: true,
    operator: false,
  },
  {
    key: PERMISSION_KEY.ENV_DELETE,
    resource: '环境',
    operation: '删除环境',
    description: '',
    admin: true,
    developer: false,
    sre: true,
    operator: false,
  },
];

/** 权限展示元数据：名称、说明及是否管理员专属 */
export interface PermissionMeta {
  description: string;
  isAdminOnly?: boolean;
  title: string;
}

/** 由权限目录派生的展示元数据，避免名称与说明重复维护 */
export const PERMISSION_META_MAP: Record<string, PermissionMeta> = Object.fromEntries(
  PERMISSION_LIST.map(item => [
    item.key,
    {
      title: item.operation,
      description: item.description,
      isAdminOnly: item.isAdminOnly,
    },
  ]),
);
