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

import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useImageRegistryCredential } from '~/composables/use-image-registry-credential';

const { getWorkspaceImageRegistryCredential } = vi.hoisted(() => ({
  getWorkspaceImageRegistryCredential: vi.fn(),
}));

vi.mock('~/api/modules/v1', () => ({ WorkspaceService: { getWorkspaceImageRegistryCredential } }));
vi.mock('~/stores/space', () => ({ useSpaceStore: () => ({ currentSpace: 'ws-1' }) }));

describe('useImageRegistryCredential', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
    getWorkspaceImageRegistryCredential.mockResolvedValue({
      password: 'registry-secret',
      registry: 'repo.example.com',
      username: 'registry-user',
    });
  });

  it('does not call the credential API before the user asks for the secret', () => {
    const { credential } = useImageRegistryCredential();

    expect(credential.value).toBeNull();
    expect(getWorkspaceImageRegistryCredential).not.toHaveBeenCalled();
  });

  it('fetches with the current workspace and reuses the cached credential', async () => {
    const { loadCredential } = useImageRegistryCredential();

    const first = await loadCredential();
    const second = await loadCredential();

    expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledTimes(1);
    expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledWith({ workspaceID: 'ws-1' });
    expect(second).toBe(first);
    expect(second?.password).toBe('registry-secret');
  });

  it('fetches again when a refresh is forced', async () => {
    const { loadCredential } = useImageRegistryCredential();
    await loadCredential();

    await loadCredential('ws-1', true);

    expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledTimes(2);
  });

  it('does not cache a failed request', async () => {
    getWorkspaceImageRegistryCredential.mockRejectedValueOnce(new Error('403'));
    const { loadCredential } = useImageRegistryCredential();

    await expect(loadCredential()).rejects.toThrow('403');
    await expect(loadCredential()).resolves.toMatchObject({ password: 'registry-secret' });
    expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledTimes(2);
  });
});
