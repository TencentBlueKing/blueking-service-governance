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

import { Message } from 'bkui-vue';
import { clone, isObject, merge } from 'lodash-es';
import { objectToQueryParams } from '~/common/util';

import { type Config, fetch, interceptors } from './interceptors';
import { appendTraceId, appendTraceIdToDetails, attachTraceId, getTraceId } from './trace-id';

// 后端错误明细中的 extras 会携带权限申请所需的角色用户组 ID。
type ErrorDetail = {
  code?: string;
  extras?: Record<string, string>;
  message?: string;
  module?: string;
  system?: string;
};
type HttpMethods = 'DELETE' | 'GET' | 'PATCH' | 'POST' | 'PUT';
type RequestParams = Record<string, unknown>;
type ResponseData = Record<string, unknown> & {
  code?: number;
  data?: unknown;
  error?: {
    code?: string;
    details?: ErrorDetail[];
    message?: string;
    traceId?: string;
  };
  status?: number;
  traceId?: string;
};

/**
 * 解析 409「命名空间已被占用」错误，将 extras 中的占用信息格式化为可读文案
 * @returns 未命中错误码或信息不完整时返回 undefined
 */
function getOccupiedNamespaceError(status: number, res: ResponseData) {
  if (status !== 409 || !Array.isArray(res.error?.details)) return;

  const extras = res.error.details.find(item => item?.code === 'ENV_CLUSTER_NAMESPACE_OCCUPIED')?.extras;
  if (!extras?.clusterID || !extras.namespace || !extras.occupiedByWorkspaceID || !extras.occupiedByEnvName) return;

  const { clusterID, namespace, occupiedByWorkspaceID, occupiedByEnvName } = extras;
  return {
    overview: window.i18n.t('集群 {0} 的命名空间 {1} 已被工作空间 {2} 下的环境 {3} 占用', [
      clusterID,
      namespace,
      occupiedByWorkspaceID,
      occupiedByEnvName,
    ]),
    details: extras,
  };
}

interceptors.response.use(
  async (response: Response, config: Config) => {
    // 流式响应和文件下载需要立即返回原始 Response，不能预先读取成功响应体。
    // 错误响应仍按原逻辑解析，以便后续展示后端返回的错误详情。
    const res =
      config.originalResponse && response.ok
        ? {}
        : await resultReduction(response.clone(), config).catch((): ResponseData => ({}));
    // Trace ID 仅用于失败提示和错误对象透传，不写入成功响应数据。
    const traceId = getTraceId(response);
    let resolveRes;
    if (config.originalResponse) {
      // 返回原生response
      resolveRes = response;
    } else if (config.needRes) {
      // 返回后端完整response
      resolveRes = res;
    } else {
      // 返回data字段
      resolveRes = res.data;
    }

    // Cookie 过期。/simple_account/info 的 401 体里带登录地址，字段已改为 loginURL。
    // is_signin=1 让已有 OA 登录态时不再弹登录页。退出登录不能带这个参数，否则清不掉登录态
    if (response.status === 401) {
      window.location.href = `${resolveLoginURL(res)}?is_signin=1&c_url=${window.location.href}`;
      return Promise.reject(new Error('Unauthorized'));
    }

    // 无权限。后端 message 已随语言返回；没有 message 时再用前端词条。
    if (response.status === 403) {
      const permissionMessage = res?.error?.message || window.i18n.t('无权限');
      // 默认请求仍提示无权限；权限检查页可关闭统一提示，避免和页面内容重复。
      config.interceptorErr &&
        Message({
          theme: 'error',
          actions: [
            {
              id: 'assistant',
              disabled: true,
            },
          ],
          message: {
            code: response.status,
            overview: appendTraceId(permissionMessage, traceId),
            suggestion: '',
            type: 'json',
            details: appendTraceIdToDetails(res?.error || {}, traceId),
          },
        });
      // 保留后端错误体和 Trace ID，供关闭默认提示的页面识别具体权限错误。
      attachTraceId(res, traceId);
      return Promise.reject(
        config?.needStatus
          ? {
              ...res,
              status: response.status,
              statusText: response.statusText,
            }
          : res,
      );
    }

    // 默认使用 Message 弹窗，特殊错误使用 UI 展示异常
    if (response.status === 400) {
      config.interceptorErr &&
        Message({
          theme: 'error',
          actions: [
            {
              id: 'assistant',
              disabled: true,
            },
          ],
          message: {
            code: response.status,
            overview: appendTraceId(res?.error?.message || window.i18n.t('请求异常'), traceId),
            suggestion: '',
            type: 'json',
            details: appendTraceIdToDetails(res?.error || {}, traceId),
          },
        });
      // 同时透传到拒绝对象，供关闭默认拦截的页面级错误处理复用。
      attachTraceId(res, traceId);
      return Promise.reject(res);
    }

    // 其他异常状态
    if (response.status < 200 || response.status >= 300) {
      const occupiedNamespaceError = getOccupiedNamespaceError(response.status, res);
      config.interceptorErr &&
        Message({
          theme: 'error',
          actions: [
            {
              id: 'assistant',
              disabled: true, // 不显示助手
            },
          ],
          message: {
            code: response.status,
            overview: appendTraceId(
              occupiedNamespaceError?.overview || res?.error?.message || window.i18n.t('请求异常'),
              traceId,
            ),
            suggestion: '',
            type: 'json',
            details: appendTraceIdToDetails(occupiedNamespaceError?.details || res?.error || {}, traceId),
          },
        });
      // 关闭默认拦截时，调用方仍可从拒绝对象中取得 Trace ID。
      attachTraceId(res, traceId);
      return Promise.reject(
        config?.needStatus
          ? {
              ...res,
              status: response.status,
              statusText: response.statusText,
            }
          : res,
      );
    }

    // API状态码不正确
    if (config.validateCode && res.status !== 0 && res.code !== 0) {
      // 优化后的Messagea
      config.interceptorErr &&
        Message({
          theme: 'error',
          message: {
            code: res.status ?? res.code,
            overview: appendTraceId(window.i18n.t('请求失败'), traceId),
            suggestion: '',
            type: 'key-value',
            details: traceId ? appendTraceIdToDetails({}, traceId) : undefined,
          },
        });
      // 业务码失败同样透传 Trace ID，供页面级错误处理复用。
      attachTraceId(res, traceId);
      return Promise.reject(res);
    }

    return Promise.resolve(resolveRes);
  },
  (error: unknown, config: Config) => {
    // 请求被主动取消（路由切换等），静默处理
    if (error instanceof DOMException && error.name === 'AbortError') {
      return Promise.reject(error);
    }

    // 网络层异常（断网、DNS 解析失败、CORS 错误等），弹出提示
    if (error instanceof TypeError) {
      config.interceptorErr &&
        Message({
          theme: 'error',
          message: window.i18n.t('网络异常，请检查网络连接后重试'),
        });
      return Promise.reject(error);
    }

    // 其他未知异常，弹出通用提示
    config.interceptorErr &&
      Message({
        theme: 'error',
        message: error instanceof Error ? error.message : window.i18n.t('请求异常'),
      });
    return Promise.reject(error);
  },
);

export default class ConsoleFetch {
  config: Config; // 全局配置

  constructor(config: Config) {
    this.config = merge(
      {
        mode: 'cors',
        cache: 'default',
        credentials: 'include',
        headers: {
          'X-Requested-With': 'fetch',
          'Content-Type': 'application/json',
        },
        redirect: 'follow',
        referrerPolicy: 'no-referrer-when-downgrade',
        responseType: 'json',
        validateCode: false,
        interceptorErr: true,
      },
      config,
    );
  }
  delete<P, T>(url: string) {
    return <C extends Config>(params?: P, config?: C) => this.request<T, C>('DELETE', url, params, config);
  }
  // P 请求参数类型 T 返回类型
  get<P, T>(url: string) {
    return <C extends Config>(params?: P, config?: C) => this.request<T, C>('GET', url, params, config);
  }

  // 替换URL上的变量和删除params上的变量参数
  parseUrlAndParams(url: string, params: RequestParams = {}) {
    const variableData: RequestParams = {};
    let newUrl = url;

    // 查找URL中的所有 {var} 格式的参数
    const urlParams = url.match(/\{([^}]+)\}/g) || [];

    urlParams.forEach(param => {
      const key = param.slice(1, -1); // 移除 { } 获取参数名
      if (params[key] !== undefined) {
        variableData[key] = params[key];
        // 替换URL中的参数
        newUrl = newUrl.replace(param, String(params[key]));
        // 删除已处理的参数
        delete params[key];
      }
    });

    return {
      url: newUrl,
      params,
    };
  }

  patch<P, T>(url: string) {
    return <C extends Config>(params?: P, config?: C) => this.request<T, C>('PATCH', url, params, config);
  }

  post<P, T>(url: string) {
    return <C extends Config>(params?: P, config?: C) => this.request<T, C>('POST', url, params, config);
  }

  put<P, T>(url: string) {
    return <C extends Config>(params?: P, config?: C) => this.request<T, C>('PUT', url, params, config);
  }

  async request<T, C extends Config>(method: HttpMethods, url: string, params?: unknown, config?: C) {
    const fetchConfig = merge(
      {},
      this.config,
      {
        headers: {},
      },
      config || {},
    );
    const queryParams = fetchConfig.queryParams;
    delete fetchConfig.queryParams;
    let body: BodyInit | null | undefined;
    // 路径解析会删除路径参数，使用副本避免影响后续复用同一参数对象的请求。
    const requestParams: RequestParams = isObject(params) ? clone(params as RequestParams) : {};
    const parseData = this.parseUrlAndParams(`${fetchConfig.prefix}${url}`, requestParams);
    // GET 和 DELETE 请求参数放URL，其余请求放在body里面
    if ((method === 'GET' || method === 'DELETE') && !fetchConfig.isBodyParam) {
      const query = objectToQueryParams(parseData.params);
      parseData.url += query ? `?${query}` : '';
    } else if (fetchConfig.multipart) {
      const formData = new FormData();
      Object.entries(parseData.params).forEach(([key, value]) => appendFormDataValue(formData, key, value));
      body = formData;

      // multipart boundary 必须由浏览器生成，不能沿用默认的 application/json。
      fetchConfig.headers = headersWithoutContentType(fetchConfig.headers);
    } else {
      body = isObject(params) ? JSON.stringify(parseData.params || {}) : (params as BodyInit | null | undefined);
    }
    const query = objectToQueryParams(queryParams || {});
    if (query) {
      parseData.url += `${parseData.url.includes('?') ? '&' : '?'}${query}`;
    }

    const requestConfig: Partial<Config> = {
      method,
      ...fetchConfig,
      body,
    };
    const response = await fetch<T, C>(parseData.url, requestConfig as Partial<C>);

    return response;
  }
}

function appendFormDataValue(formData: FormData, key: string, value: unknown) {
  if (value === undefined || value === null) return;
  if (Array.isArray(value)) {
    value.forEach(item => appendFormDataValue(formData, key, item));
    return;
  }
  if (value instanceof Blob) {
    formData.append(key, value);
    return;
  }
  formData.append(key, typeof value === 'object' ? JSON.stringify(value) : String(value));
}

function headersToRecord(headers: Headers) {
  const record: Record<string, string> = {};
  headers.forEach((value, key) => {
    record[key] = value;
  });
  return record;
}

function headersWithoutContentType(headersInit: HeadersInit | undefined) {
  const headers = new Headers(headersInit);
  headers.delete('Content-Type');
  return headersToRecord(headers);
}

function resolveLoginURL(res: ResponseData) {
  const fromBody = [res.loginURL, res.login_url].find(value => typeof value === 'string' && value.trim());
  return typeof fromBody === 'string' ? fromBody.trim() : window.BK_LOGIN_URL;
}

async function resultReduction(response: Response, config: Config): Promise<ResponseData> {
  let res: ResponseData;
  switch (config.responseType) {
    case 'json':
      res = (await response.json()) as ResponseData;
      break;
    case 'text':
      res = (await response.text()) as unknown as ResponseData;
      break;
    case 'blob':
      res = (await response.blob()) as unknown as ResponseData;
      break;
    default:
      res = (await response.json()) as ResponseData;
      break;
  }
  return res;
}
