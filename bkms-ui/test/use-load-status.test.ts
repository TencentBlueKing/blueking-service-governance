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

import { describe, expect, it } from 'vitest';

import { useLoadStatus } from '../src/composables/use-load-status';

describe('useLoadStatus', () => {
  it('tracks loading, success and error with single status source', () => {
    const loadStatus = useLoadStatus();
    expect(loadStatus.isLoaded.value).toBe(false);
    expect(loadStatus.isLoading.value).toBe(false);
    expect(loadStatus.isError.value).toBe(false);

    loadStatus.start();
    expect(loadStatus.isLoading.value).toBe(true);
    expect(loadStatus.isLoaded.value).toBe(false);

    loadStatus.succeed();
    expect(loadStatus.isLoading.value).toBe(false);
    expect(loadStatus.isLoaded.value).toBe(true);
    expect(loadStatus.isError.value).toBe(false);

    loadStatus.fail();
    expect(loadStatus.isLoaded.value).toBe(true);
    expect(loadStatus.isError.value).toBe(true);

    loadStatus.reset();
    expect(loadStatus.isLoaded.value).toBe(false);
    expect(loadStatus.isError.value).toBe(false);
  });
});
