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

/** 编辑应用本体配置，与部署权限独立，勾选「部署到环境」时不自动连带勾上 */
export const EDIT_APP_PERMISSION_KEY = 'app.edit';

export const OBSERVATION_PERMISSION_KEY = 'app.observation.view';

export const BUILTIN_ROLE_CODES: IRole[] = ['admin', 'developer', 'sre', 'operator'];

/** 后端始终补齐，权限面板默认勾选且不可取消 */
export const BASE_PERMISSION_KEYS = ['space.view', 'app.view', 'env.view'];

/** 指定应用时，这三项权限是空间级/跨应用操作，无法按应用限定 */
export const APP_SCOPE_FORBIDDEN_KEYS = ['space.edit', 'space.delete', 'app.create'];

/** 外部调用时记得国际化处理 */
export const PERMISSION_LIST = [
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
    key: 'space.create',
    resource: '空间',
    operation: '创建空间',
    admin: true,
    developer: false,
    sre: false,
    operator: false,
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
    key: 'app.create',
    resource: '应用',
    operation: '创建应用',
    admin: true,
    developer: true,
    sre: true,
    operator: false,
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
    /** 应用和环境的「观测数据」页，嵌入监控 APM。APM 只能按环境授权，不区分应用 */
    key: OBSERVATION_PERMISSION_KEY,
    resource: '应用',
    operation: '查看观测数据',
    admin: true,
    developer: true,
    sre: true,
    operator: true,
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

/** 按后端返回的 key 和顺序展示权限项；本地表只提供展示元数据 */
export function availablePermissions(keys: string[]) {
  const metadata = new Map(PERMISSION_LIST.map(item => [item.key, item]));
  return keys.map(key => {
    const item = metadata.get(key);
    // 后端新增权限项时降级为原始 key，避免整块权限面板因契约不一致渲染失败
    if (!item) {
      console.error(`未登记的权限项：${key}`);
      return { key, operation: key, resource: key };
    }
    return { key, operation: item.operation, resource: item.resource };
  });
}

/** 内置角色的权限项，和上面的权限模型保持一致 */
export function builtinRolePermissions(role: IRole, keys: string[]) {
  const metadata = new Map(PERMISSION_LIST.map(item => [item.key, item]));
  return keys.filter(key => metadata.get(key)?.[role]);
}

/** 权限勾选面板按资源类型分组 */
export function permissionGroups(keys: string[]) {
  const groups: { items: { key: string; operation: string }[]; resource: string }[] = [];
  for (const item of availablePermissions(keys)) {
    const group = groups.find(entry => entry.resource === item.resource);
    const entry = { key: item.key, operation: item.operation };
    if (group) group.items.push(entry);
    else groups.push({ items: [entry], resource: item.resource });
  }
  return groups;
}

/** 指定应用时清掉已勾选的受限权限 */
export function stripAppScopeForbiddenPermissions(permissions: string[]) {
  return permissions.filter(key => !APP_SCOPE_FORBIDDEN_KEYS.includes(key));
}
