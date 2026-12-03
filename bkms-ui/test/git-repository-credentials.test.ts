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

import { effectScope, ref } from 'vue';

import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  resolveGitRepositoryProvider,
  serializeGitRepository,
  useGitRepositoryCredentials,
} from '~/composables/use-git-repository-credentials';
import { useFrontendFeaturesStore } from '~/stores/frontend-features';

import type { SourceProviderOutput } from '~/@types/v1/frontend-features';
import type {
  GitRepositoryConfig,
  GitRepositoryCredentialsOptions,
} from '~/composables/use-git-repository-credentials';

const { getFrontendFeatures, listCodeRepositories, testConnectivity } = vi.hoisted(() => ({
  getFrontendFeatures: vi.fn(),
  listCodeRepositories: vi.fn(),
  testConnectivity: vi.fn(),
}));
vi.mock('~/api/modules/v1/frontend-features', () => ({ FrontendFeaturesService: { getFrontendFeatures } }));
vi.mock('~/api/modules/v1/code-repositories', () => ({
  CodeRepositoriesService: { listCodeRepositories, testCodeRepositoryConnectivity: testConnectivity },
}));

const bareProvider: SourceProviderOutput = { name: 'Git', spec: 'bare_git', displayName: 'Git' };
const oauthProvider: SourceProviderOutput = { name: 'CommunityCI', spec: 'bkci_git', displayName: 'Blue CI' };
const repoURL = 'https://git.example.com/team/app.git';
const repo = { type: 'Git', repoURL };
const alias = 'git:team/app';
const baseline = { ...repo, repoAlias: alias };
const savedRepo = { alias, type: repo.type, url: repoURL, kind: 'managed' };

describe('Git repository credentials', () => {
  const scopes: ReturnType<typeof effectScope>[] = [];

  function mount(initial: GitRepositoryConfig, options: Partial<GitRepositoryCredentialsOptions> = {}) {
    const config = ref({ ...initial });
    const scope = effectScope();
    scopes.push(scope);
    const controller = scope.run(() =>
      useGitRepositoryCredentials({ getConfig: () => config.value, workspace: () => 'workspace-1', ...options }),
    )!;
    return { config, controller, scope };
  }

  beforeEach(() => {
    setActivePinia(createPinia());
    getFrontendFeatures.mockReset().mockResolvedValue({ sourceProviders: [bareProvider] });
    listCodeRepositories.mockReset().mockResolvedValue({ count: 0, results: [] });
    testConnectivity.mockReset().mockResolvedValue({});
    Object.defineProperty(window, 'i18n', { configurable: true, value: { t: (key: string) => key } });
  });
  afterEach(() => scopes.splice(0).forEach(scope => scope.stop()));

  it('independently tracks a successful empty source list and a failed request', async () => {
    const store = useFrontendFeaturesStore();
    getFrontendFeatures.mockRejectedValueOnce(new Error('unavailable')).mockResolvedValueOnce({ sourceProviders: [] });
    const first = store.ensureSourceProviders();
    const second = store.ensureSourceProviders();
    await expect(Promise.all([first, second])).resolves.toEqual([false, false]);
    expect(getFrontendFeatures).toHaveBeenCalledTimes(1);
    expect(store.sourceProvidersError).toBe(true);
    await expect(store.ensureSourceProviders()).resolves.toBe(true);
    expect(store.sourceProviders).toEqual([]);
    expect(store.sourceProvidersLoaded).toBe(true);
    expect(store.sourceProvidersError).toBe(false);
    await store.ensureSourceProviders();
    expect(getFrontendFeatures).toHaveBeenCalledTimes(2);
  });

  it.each(['TGit', 'GitHub', '', undefined])(
    'uses the backend default for legacy name %s when no exact match exists',
    name => {
      expect(resolveGitRepositoryProvider(name, [bareProvider, oauthProvider])).toEqual(oauthProvider);
      expect(resolveGitRepositoryProvider(name, [bareProvider])).toEqual(bareProvider);
    },
  );

  it('preserves exact configured names ahead of legacy mapping', () => {
    const renamedBare = { ...bareProvider, name: 'TGit' };
    expect(resolveGitRepositoryProvider('TGit', [oauthProvider, renamedBare])).toEqual(renamedBare);
    expect(resolveGitRepositoryProvider('unknown', [oauthProvider])).toBeUndefined();
    expect(resolveGitRepositoryProvider('', [])).toBeUndefined();
  });

  it('preflights public repositories without credentials', async () => {
    const { controller } = mount({ ...repo, username: '', password: '' });
    expect(await controller.ensureReady()).toBe(true);
    expect(testConnectivity).toHaveBeenCalledExactlyOnceWith(
      { workspaceID: 'workspace-1', ...repo },
      { interceptorErr: false },
    );
  });

  it('passes format and credential constraints through to the API and shows its detail', async () => {
    const invalid = { ...repo, repoURL: 'http://git.example.com/team/app', password: ' secret ' };
    const { controller } = mount(invalid);
    testConnectivity.mockRejectedValueOnce({
      error: { message: '请求参数错误', details: [{ message: '仓库地址必须以 .git 结尾' }] },
    });
    expect(await controller.ensureReady()).toBe(false);
    expect(controller.message.value).toBe('仓库地址必须以 .git 结尾');
    expect(controller.fieldErrors.value).toEqual({});
    expect(testConnectivity).toHaveBeenCalledExactlyOnceWith(
      { workspaceID: 'workspace-1', ...invalid },
      { interceptorErr: false },
    );
  });

  it('protects potentially saved credentials when lookup fails, allowing an explicit account to be tested', async () => {
    listCodeRepositories.mockRejectedValue(new Error('unavailable'));
    const { config, controller } = mount(baseline, { isEditMode: true, getBaseline: () => baseline });
    expect(await controller.ensureReady()).toBe(false);
    expect(controller.fieldErrors.value.username).toBe('请输入仓库账号');
    expect(testConnectivity).not.toHaveBeenCalled();

    expect(await controller.testConnectivity()).toBe(true);
    expect(testConnectivity).toHaveBeenLastCalledWith(
      { workspaceID: 'workspace-1', ...repo },
      { interceptorErr: false },
    );
    expect(await controller.ensureReady()).toBe(false);

    config.value.username = 'saved-user';
    expect(await controller.ensureReady()).toBe(true);
    expect(testConnectivity).toHaveBeenLastCalledWith(
      { workspaceID: 'workspace-1', ...repo, username: 'saved-user' },
      { interceptorErr: false },
    );
    expect(testConnectivity).toHaveBeenCalledTimes(2);
  });

  it('waits for a pending metadata lookup before saving the retained account without a password', async () => {
    let completeLookup!: (response: { count: number; results: unknown[] }) => void;
    listCodeRepositories.mockReturnValueOnce(new Promise(resolve => (completeLookup = resolve)));
    const { config, controller } = mount(baseline, { isEditMode: true, getBaseline: () => baseline });
    const ready = controller.ensureReady();
    await vi.waitFor(() => expect(listCodeRepositories).toHaveBeenCalled());
    expect(testConnectivity).not.toHaveBeenCalled();

    completeLookup({
      count: 1,
      results: [{ ...savedRepo, hasCredential: true, username: 'saved-user' }],
    });
    await expect(ready).resolves.toBe(true);
    expect(controller.username.value).toBe('saved-user');
    expect(config.value.username).toBeUndefined();
    expect(testConnectivity).toHaveBeenCalledExactlyOnceWith(
      { workspaceID: 'workspace-1', ...repo, username: 'saved-user' },
      { interceptorErr: false },
    );
  });

  it('keeps username and password entered while the saved account lookup was pending', async () => {
    let completeLookup!: (response: { count: number; results: unknown[] }) => void;
    listCodeRepositories.mockReturnValueOnce(new Promise(resolve => (completeLookup = resolve)));
    const { config, controller } = mount(baseline, { isEditMode: true, getBaseline: () => baseline });
    await vi.waitFor(() => expect(listCodeRepositories).toHaveBeenCalled());
    controller.username.value = 'new-user';
    config.value.password = 'replacement';
    const ready = controller.ensureReady();
    completeLookup({ count: 1, results: [{ ...savedRepo, hasCredential: true, username: 'saved-user' }] });

    await expect(ready).resolves.toBe(true);
    expect(controller.hasSavedCredential.value).toBe(false);
    expect(testConnectivity).toHaveBeenCalledExactlyOnceWith(
      { workspaceID: 'workspace-1', ...repo, username: 'new-user', password: 'replacement' },
      { interceptorErr: false },
    );
  });

  it('finds the exact managed repository on the next page and allows an existing public repository to be saved', async () => {
    const similar = Array.from({ length: 5 }, (_, index) => ({
      ...savedRepo,
      alias: `${alias}-mirror-${index}`,
      hasCredential: true,
      username: 'mirror-user',
    }));
    listCodeRepositories.mockResolvedValueOnce({ count: 6, results: similar }).mockResolvedValueOnce({
      count: 6,
      results: [{ ...savedRepo, hasCredential: false }],
    });
    const { config, controller } = mount(baseline, { isEditMode: true, getBaseline: () => baseline });
    await expect(controller.ensureReady()).resolves.toBe(true);
    expect(listCodeRepositories.mock.calls.map(([query]) => query)).toEqual([
      { workspaceID: 'workspace-1', keyword: alias, page: 1, pageSize: 5 },
      { workspaceID: 'workspace-1', keyword: alias, page: 2, pageSize: 5 },
    ]);
    expect(config.value.username).toBeFalsy();
    expect(testConnectivity).toHaveBeenCalledExactlyOnceWith(
      { workspaceID: 'workspace-1', ...repo },
      { interceptorErr: false },
    );
  });

  it('allows an edited source to change to a new public repository without an account', async () => {
    const replacement = { ...repo, repoURL: 'https://git.example.com/team/public.git' };
    const { controller } = mount(replacement, { isEditMode: true, getBaseline: () => repo });
    expect(await controller.ensureReady()).toBe(true);
    expect(testConnectivity).toHaveBeenCalledExactlyOnceWith(
      { workspaceID: 'workspace-1', ...replacement },
      { interceptorErr: false },
    );
  });

  it('does not use the connectivity endpoint for OAuth', async () => {
    getFrontendFeatures.mockResolvedValue({ sourceProviders: [oauthProvider] });
    const { controller } = mount({ type: 'TGit', repoURL, repoAlias: 'team/app' });
    expect(await controller.ensureReady()).toBe(true);
    expect(testConnectivity).not.toHaveBeenCalled();
  });

  it('ignores stale test responses and reuses a successful check for unchanged inputs', async () => {
    let resolveCheck!: (value: object) => void;
    testConnectivity.mockReturnValueOnce(new Promise(resolve => (resolveCheck = resolve)));
    const { config, controller } = mount({ ...repo, username: 'user', password: 'old' });
    const checking = controller.testConnectivity();
    await vi.waitFor(() => expect(testConnectivity).toHaveBeenCalledTimes(1));
    config.value.password = 'new';
    resolveCheck({});
    expect(await checking).toBe(false);
    expect(controller.status.value).toBe('idle');

    expect(await controller.testConnectivity()).toBe(true);
    expect(await controller.ensureReady()).toBe(true);
    expect(testConnectivity).toHaveBeenCalledTimes(2);
  });

  it('serializes fields for the configured provider without modifying the form', () => {
    const bare = { ...repo, username: 'user', password: '', repoAlias: 'old-alias', defaultBranch: 'main' };
    expect(serializeGitRepository(bare, [bareProvider])).toEqual({
      ...repo,
      username: 'user',
      defaultBranch: 'main',
    });
    expect(bare.repoAlias).toBe('old-alias');

    const oauth = { ...bare, type: 'TGit', password: 'old' };
    expect(serializeGitRepository(oauth, [bareProvider, oauthProvider])).toEqual({
      type: oauthProvider.name,
      repoURL,
      repoAlias: 'old-alias',
      defaultBranch: 'main',
    });
  });
});
