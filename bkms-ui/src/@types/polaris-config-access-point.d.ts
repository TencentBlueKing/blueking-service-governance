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

import type {
  GetImportedPolarisServiceInput,
  PolarisConfigOutputObj,
} from '~/@types/v1/polaris-config';

/**
 * 北极星配置的接入点字段后端 swagger 尚未生成，前端先按可选扩展。
 * 后端就绪并重新执行 pnpm gen:api:v1 后，可删除本文件并改回 v1 类型。
 */

/** 配置列表/详情返回所属接入点，后端未返回时前端按生效环境推导 */
export type PolarisConfigOutputWithAccessPoint = PolarisConfigOutputObj & {
  accessPointID?: string;
  accessPointName?: string;
};

/** 引入已有服务时指定到哪个接入点查询 */
export type GetImportedPolarisServiceInputWithAccessPoint = GetImportedPolarisServiceInput & {
  accessPointID?: string;
};
