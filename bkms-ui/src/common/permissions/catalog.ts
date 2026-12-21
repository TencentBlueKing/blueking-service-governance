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

export type IRole = 'admin' | 'developer' | 'operator' | 'sre';

/** 部署、回滚、下架都算这一项 */
export const DEPLOY_PERMISSION_KEY = 'env.deploy';

/** 编辑应用配置，与部署权限独立，勾选「部署到环境」时不自动连带勾上 */
export const EDIT_APP_PERMISSION_KEY = 'app.edit';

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

export const OBSERVATION_PERMISSION_KEY = 'app.observation.view';

/** 仅前端静态展示的「成员与角色管理」权限，不对应后端可授权权限 */
export const ADMIN_ONLY_MEMBER_ROLE_KEY = '__admin_only__.member_role_manage';

export const BUILTIN_ROLE_CODES: IRole[] = ['admin', 'developer', 'sre', 'operator'];

/** 后端始终补齐，权限面板默认勾选且不可取消 */
export const BASE_PERMISSION_KEYS = ['space.view', 'app.view', 'env.view'];

/** 权限目录项：权限 key、展示名，以及各内置角色默认是否拥有该权限 */
export interface PermissionItem {
  admin: boolean;
  developer: boolean;
  /** 仅前端展示项，不参与后端权限清单映射和内置角色权限计算 */
  displayOnly?: boolean;
  key: string;
  operation: string;
  operator: boolean;
  resource: string;
  sre: boolean;
}

/** 外部调用时记得国际化处理 */
export const PERMISSION_LIST: PermissionItem[] = [
  {
    key: 'space.view',
    resource: '空间',
    operation: '查看空间',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
  },
  {
    key: 'space.edit',
    resource: '空间',
    operation: '编辑空间',
    admin: true,
    developer: false,
    sre: false,
    operator: false,
  },
  {
    key: 'space.delete',
    resource: '空间',
    operation: '删除空间',
    admin: true,
    developer: false,
    sre: false,
    operator: false,
  },
  {
    key: ADMIN_ONLY_MEMBER_ROLE_KEY,
    resource: '空间',
    operation: '成员与角色管理',
    admin: true,
    developer: false,
    sre: false,
    operator: false,
    displayOnly: true,
  },
  {
    key: 'app.view',
    resource: '应用',
    operation: '查看应用',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
  },
  {
    key: 'app.create',
    resource: '应用',
    operation: '创建应用',
    admin: true,
    developer: true,
    sre: true,
    operator: false,
  },
  {
    key: EDIT_APP_PERMISSION_KEY,
    resource: '应用',
    operation: '编辑应用',
    admin: true,
    developer: true,
    sre: true,
    operator: false,
  },
  {
    key: 'app.delete',
    resource: '应用',
    operation: '删除应用',
    admin: true,
    developer: true,
    sre: false,
    operator: false,
  },
  {
    key: 'env.view',
    resource: '环境',
    operation: '查看环境',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
  },
  {
    /** 应用和环境的「观测数据」页，嵌入监控 APM。APM 只能按环境授权，不区分应用 */
    key: OBSERVATION_PERMISSION_KEY,
    resource: '环境',
    operation: '查看观测数据',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
  },
  {
    key: DEPLOY_PERMISSION_KEY,
    resource: '环境',
    operation: '部署到环境',
    admin: true,
    developer: true,
    sre: true,
    operator: false,
  },
  {
    key: 'env.create',
    resource: '环境',
    operation: '创建环境',
    admin: true,
    developer: false,
    sre: true,
    operator: false,
  },
  {
    key: 'env.edit',
    resource: '环境',
    operation: '编辑环境',
    admin: true,
    developer: false,
    sre: true,
    operator: false,
  },
  {
    key: 'env.delete',
    resource: '环境',
    operation: '删除环境',
    admin: true,
    developer: false,
    sre: true,
    operator: false,
  },
];
