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
import { describe, expect, it, vi } from 'vitest';
import useSubmitLock from '~/composables/use-submit-lock';

describe('提交锁', () => {
  it('同一 key 的请求在途时，后续提交被忽略', async () => {
    const { runWithLock } = useSubmitLock();
    let finish: () => void = () => {};
    const task = vi.fn(
      () =>
        new Promise<void>(resolve => {
          finish = resolve;
        }),
    );

    const first = runWithLock('APP_NAME', task);
    const second = runWithLock('APP_NAME', task);
    expect(task).toHaveBeenCalledTimes(1);

    finish();
    await expect(first).resolves.toBeUndefined();
    await expect(second).resolves.toBeUndefined();
  });

  it('请求成功后释放锁，同一 key 可以再次提交', async () => {
    const { runWithLock } = useSubmitLock();
    const task = vi.fn().mockResolvedValue('ok');

    await expect(runWithLock('APP_NAME', task)).resolves.toBe('ok');
    await expect(runWithLock('APP_NAME', task)).resolves.toBe('ok');
    expect(task).toHaveBeenCalledTimes(2);
  });

  it('请求失败后释放锁，同一 key 可以再次提交', async () => {
    const { runWithLock } = useSubmitLock();
    const task = vi.fn().mockRejectedValueOnce(new Error('submit failed')).mockResolvedValue('ok');

    await expect(runWithLock('APP_NAME', task)).rejects.toThrow('submit failed');
    await expect(runWithLock('APP_NAME', task)).resolves.toBe('ok');
  });

  it('不同 key 互不影响，可同时提交', async () => {
    const { runWithLock } = useSubmitLock();
    let finish: () => void = () => {};
    const slow = vi.fn(
      () =>
        new Promise<void>(resolve => {
          finish = resolve;
        }),
    );
    const quick = vi.fn().mockResolvedValue('ok');

    const pending = runWithLock('APP_NAME', slow);
    await expect(runWithLock('OTHER_NAME', quick)).resolves.toBe('ok');
    expect(quick).toHaveBeenCalledTimes(1);

    finish();
    await pending;
  });

  it('暴露在途状态，供交互层禁用按钮', async () => {
    const { isLocked, runWithLock } = useSubmitLock();
    let finish: () => void = () => {};
    const task = vi.fn(
      () =>
        new Promise<void>(resolve => {
          finish = resolve;
        }),
    );

    expect(isLocked('row-1')).toBe(false);
    const pending = runWithLock('row-1', task);
    expect(isLocked('row-1')).toBe(true);

    finish();
    await pending;
    expect(isLocked('row-1')).toBe(false);
  });
});
