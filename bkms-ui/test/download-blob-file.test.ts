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

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { downloadBase64File, downloadBlobFile, downloadResponseFile } from '~/common/util';

const BLOB_URL_REVOKE_DELAY_MS = 40_000;
const OBJECT_URL = 'blob:bkms-download-test';

describe('Blob 文件下载', () => {
  let clickSpy: ReturnType<typeof vi.spyOn>;
  const createObjectURL = vi.fn(() => OBJECT_URL);
  const revokeObjectURL = vi.fn();

  beforeEach(() => {
    vi.useFakeTimers();
    createObjectURL.mockClear();
    revokeObjectURL.mockClear();
    // jsdom 未实现 Blob URL API，测试里直接挂到 URL 上。
    Object.defineProperty(URL, 'createObjectURL', { configurable: true, writable: true, value: createObjectURL });
    Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, writable: true, value: revokeObjectURL });
    clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('点击下载后不会立刻 revokeObjectURL，延迟后才释放', () => {
    downloadBlobFile(new Blob(['env=1']), 'app.env');

    expect(clickSpy).toHaveBeenCalledTimes(1);
    expect(createObjectURL).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).not.toHaveBeenCalled();

    vi.advanceTimersByTime(BLOB_URL_REVOKE_DELAY_MS - 1);
    expect(revokeObjectURL).not.toHaveBeenCalled();

    vi.advanceTimersByTime(1);
    expect(revokeObjectURL).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).toHaveBeenCalledWith(OBJECT_URL);
  });

  it('downloadResponseFile 优先使用 Content-Disposition 文件名，并延迟释放 Blob URL', async () => {
    const response = new Response('FOO=bar', {
      headers: {
        'Content-Disposition': 'attachment; filename="exported.env"',
      },
    });

    await downloadResponseFile(response, 'fallback.env');

    const anchor = clickSpy.mock.instances[0] as HTMLAnchorElement;
    expect(anchor.download).toBe('exported.env');
    expect(revokeObjectURL).not.toHaveBeenCalled();

    vi.advanceTimersByTime(BLOB_URL_REVOKE_DELAY_MS);
    expect(revokeObjectURL).toHaveBeenCalledWith(OBJECT_URL);
  });

  it('downloadBase64File 同样延迟释放 Blob URL', () => {
    downloadBase64File(btoa('pdf'), 'report.pdf', 'application/pdf');

    expect(clickSpy).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).not.toHaveBeenCalled();

    vi.advanceTimersByTime(BLOB_URL_REVOKE_DELAY_MS);
    expect(revokeObjectURL).toHaveBeenCalledWith(OBJECT_URL);
  });
});
