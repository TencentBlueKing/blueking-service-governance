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

import { beforeEach, describe, expect, it, vi } from 'vitest';

const fetchMock = vi.hoisted(() => {
  const fn = vi.fn<typeof fetch>();
  vi.stubGlobal('fetch', fn);
  return fn;
});

import { setSiteLanguage } from '~/api/modules/user';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

beforeEach(() => {
  fetchMock.mockReset();
});

describe('setSiteLanguage', () => {
  it('posts language as application/x-www-form-urlencoded', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse({ language: 'en' }));

    await setSiteLanguage('en');

    expect(fetchMock).toHaveBeenCalledOnce();
    const [url, init] = fetchMock.mock.calls[0];
    const headers = new Headers(init?.headers);
    expect(url).toBe('/i18n/setlang/');
    expect(init?.method).toBe('POST');
    expect(init?.credentials).toBe('include');
    expect(headers.get('Content-Type')).toBe('application/x-www-form-urlencoded');
    expect(String(init?.body)).toBe('language=en');
  });

  it('throws the legacy error message when the language is rejected', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse({ message: 'unsupported language', code: '1000' }, 400));

    await expect(setSiteLanguage('en')).rejects.toThrow('unsupported language');
  });
});
