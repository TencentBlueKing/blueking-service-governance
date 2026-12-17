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

import {
  ADMIN_ONLY_MEMBER_ROLE_KEY,
  DEPLOY_PERMISSION_KEY,
  EDIT_APP_PERMISSION_KEY,
  OBSERVATION_PERMISSION_KEY,
} from '~/common/permissions';

/** 权限说明分点模板：key 为文案 key，param 为占位参数 */
export interface PermissionDescriptionItem {
  key: string;
  param: string;
}

/** 权限展示元数据：名称、说明、分点说明及是否管理员专属 */
export interface PermissionMeta {
  description: string;
  /** 多项说明拆成列表；仅 1 项时按单句展示，不加圆点 */
  descriptionItems?: Array<PermissionDescriptionItem | string>;
  isAdminOnly?: boolean;
  key: string;
  title: string;
}

/** 各权限项的展示名称与说明（均为 i18n key） */
export const PERMISSION_META_MAP: Record<string, PermissionMeta> = {
  'env.view': {
    key: 'env.view',
    title: '查看环境',
    description: '查看所选范围内的环境列表、基本信息及部署状态',
    descriptionItems: [
      { key: '查看所选范围内的{0}', param: '环境列表' },
      { key: '查看所选范围内的{0}', param: '基本信息' },
      { key: '查看所选范围内的{0}', param: '部署状态' },
    ],
  },
  [DEPLOY_PERMISSION_KEY]: {
    key: DEPLOY_PERMISSION_KEY,
    title: '部署到环境',
    description: '在所选环境执行部署、回滚、移除部署、扩缩容、灰度、调整权重、编辑北极星、删除实例及创建特性环境等操作',
    descriptionItems: [
      '在所选环境执行部署',
      '在所选环境执行回滚',
      '在所选环境移除部署',
      '在所选环境扩缩容',
      '在所选环境灰度发布',
      '在所选环境调整权重',
      '在所选环境编辑北极星',
      '在所选环境删除实例',
      '在所选环境创建特性环境',
    ],
  },
  [OBSERVATION_PERMISSION_KEY]: {
    key: OBSERVATION_PERMISSION_KEY,
    title: '查看观测数据',
    description: '查看应用与环境「观测数据」页中的监控指标、调用链、日志等可观测数据',
    descriptionItems: [
      '查看应用与环境「观测数据」页中的监控指标',
      '查看应用与环境「观测数据」页中的调用链',
      '查看应用与环境「观测数据」页中的日志',
      '查看应用与环境「观测数据」页中的其他可观测数据',
    ],
  },
  'app.view': {
    key: 'app.view',
    title: '查看应用',
    description: '查看所选范围内的应用列表、实例运行状态、日志、配置、北极星及操作记录',
    descriptionItems: [
      { key: '查看所选范围内的{0}', param: '应用列表' },
      { key: '查看所选范围内的{0}', param: '实例运行状态' },
      { key: '查看所选范围内的{0}', param: '日志' },
      { key: '查看所选范围内的{0}', param: '配置' },
      { key: '查看所选范围内的{0}', param: '北极星' },
      { key: '查看所选范围内的{0}', param: '操作记录' },
    ],
  },
  'app.create': {
    key: 'app.create',
    title: '创建应用',
    description: '在当前空间下新建应用',
    descriptionItems: ['在当前空间下新建应用'],
  },
  [EDIT_APP_PERMISSION_KEY]: {
    key: EDIT_APP_PERMISSION_KEY,
    title: '编辑应用',
    description: '修改应用配置（部署配置、配置文件、环境变量）、构建配置、网络访问、组件配置及仪表盘等应用设置',
    descriptionItems: [
      '修改应用配置（部署配置、配置文件、环境变量）',
      { key: '修改{0}', param: '构建配置' },
      { key: '修改{0}', param: '网络访问' },
      { key: '修改{0}', param: '组件配置' },
      { key: '修改{0}', param: '仪表盘等应用设置' },
    ],
  },
  'app.delete': {
    key: 'app.delete',
    title: '删除应用',
    description: '',
  },
  'env.edit': {
    key: 'env.edit',
    title: '编辑环境',
    description: '修改所选环境的基本信息、环境配置（环境变量）及集群组件配置',
    descriptionItems: [
      { key: '修改所选环境的{0}', param: '基本信息' },
      { key: '修改所选环境的{0}', param: '环境配置（环境变量）' },
      { key: '修改所选环境的{0}', param: '集群组件配置' },
    ],
  },
  'env.delete': {
    key: 'env.delete',
    title: '删除环境',
    description: '',
  },
  'env.create': {
    key: 'env.create',
    title: '创建环境',
    description: '在所选生效环境范围内新建标准环境（特性环境只需对应环境的「部署到环境」权限即可创建）',
    descriptionItems: ['在所选生效环境范围内新建标准环境', '特性环境只需对应环境的「部署到环境」权限即可创建'],
  },
  'space.view': {
    key: 'space.view',
    title: '查看空间',
    description: '查看空间基本信息、成员管理、空间配置及操作记录',
    descriptionItems: [
      { key: '查看{0}', param: '空间基本信息' },
      { key: '查看{0}', param: '成员管理' },
      { key: '查看{0}', param: '空间配置' },
      { key: '查看{0}', param: '操作记录' },
    ],
  },
  'space.edit': {
    key: 'space.edit',
    title: '编辑空间',
    description:
      '修改空间基本信息、集群管理、发布策略、应用默认配置、私有构建机、框架配置模板、北极星接入点及公共环境变量等空间设置',
    descriptionItems: [
      { key: '修改{0}', param: '空间基本信息' },
      { key: '修改{0}', param: '集群管理' },
      { key: '修改{0}', param: '发布策略' },
      { key: '修改{0}', param: '应用默认配置' },
      { key: '修改{0}', param: '私有构建机' },
      { key: '修改{0}', param: '框架配置模板' },
      { key: '修改{0}', param: '北极星接入点' },
      { key: '修改{0}', param: '公共环境变量等空间设置' },
    ],
  },
  'space.delete': {
    key: 'space.delete',
    title: '删除空间',
    description: '',
  },
  [ADMIN_ONLY_MEMBER_ROLE_KEY]: {
    key: ADMIN_ONLY_MEMBER_ROLE_KEY,
    title: '成员与角色管理',
    description: '管理空间成员与自定义角色，仅内置「管理员」角色可用，自定义角色不支持授予',
    descriptionItems: ['管理空间成员与自定义角色', '仅内置「管理员」角色可用，自定义角色不支持授予'],
    isAdminOnly: true,
  },
};
