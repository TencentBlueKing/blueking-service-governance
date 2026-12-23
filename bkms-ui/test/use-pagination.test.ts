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
import usePersistentStorage from '~/composables/use-persistent-storage';

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/test-pagination' }),
}));

describe('usePagination', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('updateCount 在当前页越界时自动收回到最后一页', () => {
    const { usePagination } = usePersistentStorage();
    const { pagination, updateCount, updateCurrent } = usePagination({
      defaultLimit: 10,
      storageKey: 'pagination-clamp',
    });

    updateCount(35);
    updateCurrent(4);
    expect(pagination.current).toBe(4);

    updateCount(25);
    expect(pagination.count).toBe(25);
    expect(pagination.current).toBe(3);

    updateCount(0);
    expect(pagination.current).toBe(1);
  });

  it('updateCount 在当前页仍有效时保持页码不变', () => {
    const { usePagination } = usePersistentStorage();
    const { pagination, updateCount, updateCurrent } = usePagination({
      defaultLimit: 10,
      storageKey: 'pagination-keep',
    });

    updateCount(35);
    updateCurrent(2);
    updateCount(31);
    expect(pagination.current).toBe(2);
  });

  it('updateLimit 重置到第一页，后续 updateCount 按新 limit 计算有效页', () => {
    const { usePagination } = usePersistentStorage();
    const { pagination, updateCount, updateCurrent, updateLimit } = usePagination({
      defaultLimit: 10,
      storageKey: 'pagination-limit',
    });

    updateCount(35);
    updateCurrent(4);
    updateLimit(20);
    expect(pagination.limit).toBe(20);
    expect(pagination.current).toBe(1);

    updateCurrent(2);
    updateCount(21);
    expect(pagination.current).toBe(2);
    updateCount(20);
    expect(pagination.current).toBe(1);
  });
});
