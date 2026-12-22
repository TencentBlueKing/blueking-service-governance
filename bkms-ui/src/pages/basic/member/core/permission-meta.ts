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

import { ADMIN_ONLY_MEMBER_ROLE_KEY, PERMISSION_KEY } from '~/common/permissions';

/** 权限展示元数据：名称、说明及是否管理员专属 */
export interface PermissionMeta {
  description: string;
  isAdminOnly?: boolean;
  title: string;
}

/** 各权限项的展示名称与说明（均为 i18n key） */
export const PERMISSION_META_MAP: Record<string, PermissionMeta> = {
  [PERMISSION_KEY.ENV_VIEW]: {
    title: '查看环境',
    description: '查看所选范围内的环境列表、基本信息及部署状态',
  },
  [PERMISSION_KEY.ENV_DEPLOY]: {
    title: '部署到环境',
    description: '在所选环境执行部署、回滚、移除部署、扩缩容、灰度、调整权重、编辑北极星、删除实例及创建特性环境等操作',
  },
  [PERMISSION_KEY.APP_OBSERVATION_VIEW]: {
    title: '查看观测数据',
    description: '查看应用与环境「观测数据」页中的监控指标、调用链、日志等可观测数据',
  },
  [PERMISSION_KEY.APP_VIEW]: {
    title: '查看应用',
    description: '查看所选范围内的应用列表、实例运行状态、日志、配置、北极星及操作记录',
  },
  [PERMISSION_KEY.APP_CREATE]: {
    title: '创建应用',
    description: '在当前空间下新建应用',
  },
  [PERMISSION_KEY.APP_EDIT]: {
    title: '编辑应用',
    description: '修改应用配置（部署配置、配置文件、环境变量）、构建配置、网络访问、组件配置及仪表盘等应用设置',
  },
  [PERMISSION_KEY.APP_DELETE]: {
    title: '删除应用',
    description: '',
  },
  [PERMISSION_KEY.ENV_EDIT]: {
    title: '编辑环境',
    description: '修改所选环境的基本信息、环境配置（环境变量）及集群组件配置',
  },
  [PERMISSION_KEY.ENV_DELETE]: {
    title: '删除环境',
    description: '',
  },
  [PERMISSION_KEY.ENV_CREATE]: {
    title: '创建环境',
    description: '在所选生效环境范围内新建标准环境（特性环境只需对应环境的「部署到环境」权限即可创建）',
  },
  [PERMISSION_KEY.SPACE_VIEW]: {
    title: '查看空间',
    description: '查看空间基本信息、成员管理、空间配置及操作记录',
  },
  [PERMISSION_KEY.SPACE_EDIT]: {
    title: '编辑空间',
    description:
      '修改空间基本信息、集群管理、发布策略、应用默认配置、私有构建机、框架配置模板、北极星接入点及公共环境变量等空间设置',
  },
  [PERMISSION_KEY.SPACE_DELETE]: {
    title: '删除空间',
    description: '',
  },
  [ADMIN_ONLY_MEMBER_ROLE_KEY]: {
    title: '成员与角色管理',
    description: '管理空间成员与自定义角色，仅内置「管理员」角色可用，自定义角色不支持授予',
    isAdminOnly: true,
  },
};
