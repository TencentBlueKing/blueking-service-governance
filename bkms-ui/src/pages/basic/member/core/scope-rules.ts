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

import { ADMIN_ONLY_MEMBER_ROLE_KEY, BASE_PERMISSION_KEYS, PERMISSION_KEY } from '~/common/permissions';

import { PERMISSION_META_MAP } from './permission-meta';

/** 应用生效范围模式：全部应用或指定应用 */
export type AppScopeMode = 'all' | 'apps';
/** 环境生效范围模式：全部环境 / 指定环境 / 按环境类型 */
export type EnvScopeMode = 'all' | 'envs' | 'types';

/** 生效环境范围选择模型：表单草稿、选择器与徽标展示共用字段 */
export interface EnvScopeSelection {
  envIDs: string[];
  envMode: EnvScopeMode;
  envTypes: string[];
}

/** 常用预设按钮配置：id、展示名与包含的权限 key */
export interface PermissionPreset {
  id: string;
  keys: string[];
  label: string;
}

/** 生效范围表单草稿模型 */
export interface ScopeDraft extends EnvScopeSelection {
  appIDs: string[];
  appMode: AppScopeMode;
  /** 历史角色里既无 id、按 name 也查不到的环境名，需要提示用户重新选择 */
  unresolvedEnvNames?: string[];
}

/**
 * 前端已知权限 key 分组；后端新增权限必须先在前端权限定义中登记，
 * 未登记的权限不会进入选择、查看与聚合展示（不做未知权限兜底）
 */
/** 卡片 1 上半区：应用管理（app.create 为空间级权限，仅全部应用范围下可选） */
export const APP_ENTITY_PERMISSION_KEYS = [
  PERMISSION_KEY.APP_VIEW,
  PERMISSION_KEY.APP_CREATE,
  PERMISSION_KEY.APP_EDIT,
  PERMISSION_KEY.APP_DELETE,
] as const;

/** 卡片 1 下半区：部署与观测（按所选生效环境生效） */
export const APP_ENV_PERMISSION_KEYS = [PERMISSION_KEY.ENV_DEPLOY, PERMISSION_KEY.APP_OBSERVATION_VIEW] as const;

/** 卡片 2：环境管理（按所选生效环境生效：支持全部环境 / 按环境类型 / 指定环境） */
export const ENV_MANAGE_PERMISSION_KEYS = [
  PERMISSION_KEY.ENV_VIEW,
  PERMISSION_KEY.ENV_CREATE,
  PERMISSION_KEY.ENV_EDIT,
  PERMISSION_KEY.ENV_DELETE,
] as const;

/** 卡片 3：空间管理（不区分环境；含独立只读「成员与角色管理」） */
export const SPACE_MANAGE_PERMISSION_KEYS = [
  PERMISSION_KEY.SPACE_VIEW,
  PERMISSION_KEY.SPACE_EDIT,
  PERMISSION_KEY.SPACE_DELETE,
  ADMIN_ONLY_MEMBER_ROLE_KEY,
] as const;

/** 权限生效范围类型：空间级 / 应用级 / 环境级 / 应用+环境级 */
export type PermissionScopeKind = 'app' | 'app-env' | 'env' | 'space';

/** 全部空间生效（不区分环境） */
const SPACE_LEVEL_PERMISSION_KEYS = new Set<string>([
  PERMISSION_KEY.SPACE_VIEW,
  PERMISSION_KEY.SPACE_EDIT,
  PERMISSION_KEY.SPACE_DELETE,
  PERMISSION_KEY.APP_CREATE,
  ADMIN_ONLY_MEMBER_ROLE_KEY,
]);

/** 仅按应用范围生效（不区分环境） */
const APP_ONLY_PERMISSION_KEYS = new Set<string>([
  PERMISSION_KEY.APP_VIEW,
  PERMISSION_KEY.APP_EDIT,
  PERMISSION_KEY.APP_DELETE,
]);

/** 仅按生效环境生效（环境管理 + 查看环境 + 按环境隔离的观测数据） */
const ENV_ONLY_PERMISSION_KEYS = new Set<string>([
  PERMISSION_KEY.ENV_VIEW,
  PERMISSION_KEY.APP_OBSERVATION_VIEW,
  PERMISSION_KEY.ENV_CREATE,
  PERMISSION_KEY.ENV_EDIT,
  PERMISSION_KEY.ENV_DELETE,
]);

/** 根据权限 key 判定其生效范围类型，未登记的权限按「应用+环境」处理 */
export function getPermissionScopeKind(key: string): PermissionScopeKind {
  if (SPACE_LEVEL_PERMISSION_KEYS.has(key)) return 'space';
  if (APP_ONLY_PERMISSION_KEYS.has(key)) return 'app';
  if (ENV_ONLY_PERMISSION_KEYS.has(key)) return 'env';
  return 'app-env';
}

/** 3 个快捷预设：仅查看 / 部署与观测 / 环境管理 */
export const PERMISSION_PRESETS: PermissionPreset[] = [
  {
    id: 'view-only',
    label: '仅查看',
    keys: [],
  },
  {
    id: 'env-deploy-ops',
    label: '部署与观测',
    keys: [PERMISSION_KEY.ENV_DEPLOY, PERMISSION_KEY.APP_OBSERVATION_VIEW],
  },
  {
    id: 'env-admin',
    label: '环境管理',
    keys: [
      PERMISSION_KEY.ENV_DEPLOY,
      PERMISSION_KEY.APP_OBSERVATION_VIEW,
      PERMISSION_KEY.ENV_CREATE,
      PERMISSION_KEY.ENV_EDIT,
      PERMISSION_KEY.ENV_DELETE,
    ],
  },
];

/** 按当前应用范围与生效环境过滤掉不可用的权限，并补齐基础查看权限 */
export function filterAllowedPermissions(
  permissions: string[],
  appMode: AppScopeMode,
  envMode: EnvScopeMode,
): string[] {
  const normalized = normalizeSubmittedPermissions(permissions);
  const allowed = normalized.filter(
    key => BASE_PERMISSION_KEYS.includes(key) || !getPermissionDisabledReason(key, appMode, envMode),
  );
  return [...new Set([...BASE_PERMISSION_KEYS, ...allowed])];
}

/**
 * 范围联动禁用规则：
 * - 应用管理（查看/创建/编辑/删除应用）：不区分环境，切换生效环境绝不禁用；其中「创建应用」新建的是空间级新应用，限定指定应用时需选择「全部应用」
 * - 部署与观测（查看观测数据/部署到环境）：按所选生效环境生效，任意应用/环境范围均可选
 * - 环境管理（查看/创建/编辑/删除环境）：按所选生效环境（全部环境 / 按环境类型 / 指定环境）生效，任意应用/环境范围均可选
 * - 创建环境：指定环境是封闭名单，新建环境不会自动进入该名单，仅全部环境或按环境类型可选
 * - 空间管理（编辑/删除空间）：不区分环境，仅限定指定应用时需选择「全部应用」
 */
export function getPermissionDisabledReason(key: string, appMode: AppScopeMode, envMode: EnvScopeMode): string {
  if (key === ADMIN_ONLY_MEMBER_ROLE_KEY || PERMISSION_META_MAP[key]?.isAdminOnly) {
    return '管理空间成员与自定义角色，仅内置「管理员」角色可用，自定义角色不支持授予';
  }
  if (BASE_PERMISSION_KEYS.includes(key)) {
    return '';
  }

  /** 创建应用与空间管理作用于整个空间（不区分环境），仅在限定指定应用时不可选 */
  if (SPACE_LEVEL_PERMISSION_KEYS.has(key)) {
    return appMode === 'apps' ? '需选择「全部应用」' : '';
  }

  if (key === PERMISSION_KEY.ENV_CREATE && envMode === 'envs') {
    return '指定环境不包含之后新建的环境，请改为「全部环境」或「按环境类型」';
  }

  return '';
}

/**
 * 规范化提交给后端的权限数组：补齐 3 项必选查看、剔除纯展示只读项，
 * 同时剔除前端未登记的未知权限 key（未知权限需走需求补充前端定义，不做兜底）
 */
export function normalizeSubmittedPermissions(permissions: string[]): string[] {
  const real = permissions.filter(
    key =>
      Boolean(PERMISSION_META_MAP[key]) && key !== ADMIN_ONLY_MEMBER_ROLE_KEY && !PERMISSION_META_MAP[key]?.isAdminOnly,
  );
  return [...new Set([...BASE_PERMISSION_KEYS, ...real])];
}
