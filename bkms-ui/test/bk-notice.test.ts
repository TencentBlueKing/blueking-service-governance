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

import { afterEach, describe, expect, it, vi } from 'vitest';
import { getNoticeApiUrl, getNoticeRequestHeaders } from '~/common/bk-notice';

afterEach(() => {
  vi.unstubAllEnvs();
});

describe('getNoticeApiUrl', () => {
  it('uses the same-origin proxy so the tenant header does not trigger a cross-origin preflight', () => {
    vi.stubEnv('BK_NODE_ENV', 'production');
    vi.stubEnv('BK_API_URL_TMPL', 'https://{api_name}.apigw.example.com');

    expect(getNoticeApiUrl()).toBe('/bk-notice-proxy/prod/apigw/v1/get_user_announcement?platform=bkms');
  });

  it('uses the stage gateway outside production', () => {
    vi.stubEnv('BK_NODE_ENV', 'development');
    vi.stubEnv('BK_API_URL_TMPL', 'https://{api_name}.apigw.example.com');

    expect(getNoticeApiUrl()).toBe('/bk-notice-proxy/stage/apigw/v1/get_user_announcement?platform=bkms');
  });

  it('keeps a custom template that is not an API gateway pattern', () => {
    vi.stubEnv('BK_API_URL_TMPL', 'https://notice.example.com/announcements');

    expect(getNoticeApiUrl()).toBe('https://notice.example.com/announcements');
  });

  it('returns an empty url when the gateway template is missing', () => {
    vi.stubEnv('BK_API_URL_TMPL', '');

    expect(getNoticeApiUrl()).toBe('');
  });
});

const proxyUrl = '/bk-notice-proxy/prod/apigw/v1/get_user_announcement?platform=bkms';

describe('getNoticeRequestHeaders', () => {
  it('sends the current tenant id for the same-origin proxy', () => {
    expect(getNoticeRequestHeaders(proxyUrl, ' system ')).toEqual({ 'X-Bk-Tenant-Id': 'system' });
  });

  it('omits the header when the tenant id is empty', () => {
    expect(getNoticeRequestHeaders(proxyUrl, '')).toBeUndefined();
    expect(getNoticeRequestHeaders(proxyUrl)).toBeUndefined();
  });

  it('omits the header for a cross-origin url so the browser does not send a preflight', () => {
    expect(getNoticeRequestHeaders('https://notice.example.com/announcements', 'system')).toBeUndefined();
  });
});
