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

/** 与 docker/docker-entrypoint.sh、vite 代理约定的同源前缀。 */
export const BK_NOTICE_PROXY_PREFIX = '/bk-notice-proxy';

/**
 * 公告接口地址。
 * 模板含 {api_name} 时走同源代理：浏览器直接请求网关并带上 X-Bk-Tenant-Id 会触发 OPTIONS 预检，
 * bk-notice 对该预检返回 404，浏览器把后续请求记成 CORS 错误。
 * 模板不是网关模板时保持原样，供自定义地址使用。
 */
export function getNoticeApiUrl() {
  const template = import.meta.env.BK_API_URL_TMPL?.trim() || '';
  if (!template) return '';
  if (!template.includes('{api_name}')) return template;
  const stage = import.meta.env.BK_NODE_ENV === 'production' ? 'prod' : 'stage';
  return `${BK_NOTICE_PROXY_PREFIX}/${stage}/apigw/v1/get_user_announcement?platform=bkms`;
}

/**
 * 只给同源代理加租户头。自定义地址仍是跨域请求，带上 X-Bk-Tenant-Id 会再次触发 OPTIONS 预检。
 * 没有租户 ID 时不传空头，避免网关仍按缺失租户拒绝。
 */
export function getNoticeRequestHeaders(apiUrl: string, tenantId?: string) {
  if (!apiUrl.startsWith(`${BK_NOTICE_PROXY_PREFIX}/`)) return undefined;
  const id = tenantId?.trim();
  return id ? { 'X-Bk-Tenant-Id': id } : undefined;
}
