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

import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue';

import { CodeRepositoriesService } from '~/api/modules/v1/code-repositories';
import { useFrontendFeaturesStore } from '~/stores/frontend-features';

import type { CodeRepositoryOutput } from '~/@types/v1/code-repositories';
import type { SourceProviderOutput } from '~/@types/v1/frontend-features';

export interface GitRepositoryConfig {
  password?: string;
  repoAlias?: string;
  repoURL?: string;
  type?: string;
  username?: string;
}

export type GitRepositoryController = ReturnType<typeof useGitRepositoryCredentials>;

export interface GitRepositoryCredentialsOptions {
  isEditMode?: boolean;
  active?: () => boolean;
  getBaseline?: () => GitRepositoryConfig | null | undefined;
  getConfig: () => GitRepositoryConfig | null | undefined;
  workspace: () => string;
}

type ConnectivityConfig = GitRepositoryConfig & { repoURL: string; type: string };

export function clearGitPasswords(
  invalidate?: () => void,
  ...configs: Array<null | undefined | { password?: string }>
) {
  invalidate?.();
  configs.forEach(config => {
    if (config) delete config.password;
  });
}

export function resolveGitRepositoryProvider(
  type: string | undefined,
  sourceProviders: readonly SourceProviderOutput[],
) {
  const provider = sourceProviders.find(item => item.name === type);
  if (provider || (type && type !== 'TGit' && type !== 'GitHub')) return provider;
  return sourceProviders.find(item => item.spec === 'bkci_git') ?? sourceProviders[0];
}

export function serializeGitRepository<T extends GitRepositoryConfig>(
  config: T,
  sourceProviders: readonly SourceProviderOutput[],
  username = config.username,
): T {
  const provider = resolveGitRepositoryProvider(config.type, sourceProviders);
  const result = { ...config, type: provider?.name ?? config.type };
  if (provider?.spec === 'bare_git') {
    delete result.repoAlias;
    if (username) result.username = username;
    else delete result.username;
    if (!result.password) delete result.password;
  } else {
    delete result.username;
    delete result.password;
  }
  return result;
}

export function useGitRepositoryCredentials(options: GitRepositoryCredentialsOptions) {
  const features = useFrontendFeaturesStore();
  const fieldErrors = ref<Partial<Record<'repoURL' | 'username', string>>>({});
  const status = ref<'checking' | 'error' | 'idle' | 'success'>('idle');
  const message = ref('');
  let revision = 0;
  let pending: Promise<boolean> | undefined;

  const active = () => options.active?.() !== false;
  const provider = computed(() => resolveGitRepositoryProvider(options.getConfig()?.type, features.sourceProviders));
  const showPassword = computed(() => provider.value?.spec === 'bare_git');
  const featuresLoading = computed(() => !features.sourceProvidersLoaded && !features.sourceProvidersError);
  const featuresError = computed(() => features.sourceProvidersError);
  const isSavedRepository = computed(() => {
    const config = options.getConfig();
    const saved = options.getBaseline?.();
    return (
      options.isEditMode &&
      showPassword.value &&
      !!saved?.repoURL &&
      saved.repoURL === config?.repoURL &&
      resolveGitRepositoryProvider(saved.type, features.sourceProviders)?.name === provider.value?.name
    );
  });
  const saved = useSavedGitRepository(options.workspace, () =>
    options.isEditMode ? options.getBaseline?.() : undefined,
  );
  const savedUsername = computed(() =>
    isSavedRepository.value && saved.repository.value?.hasCredential ? saved.repository.value.username : undefined,
  );
  const username = computed({
    get: () => options.getConfig()?.username ?? savedUsername.value,
    set: value => {
      const config = options.getConfig();
      if (config) config.username = value;
    },
  });
  const hasSavedCredential = computed(() => !!savedUsername.value && savedUsername.value === username.value);

  function invalidate() {
    revision += 1;
    pending = undefined;
    status.value = 'idle';
    message.value = '';
    fieldErrors.value = {};
  }

  watch(
    () => {
      const config = options.getConfig();
      return [active(), options.workspace(), config?.type, config?.repoURL, username.value, config?.password];
    },
    invalidate,
    { flush: 'sync' },
  );
  watch(
    active,
    isActive => {
      if (isActive && !features.sourceProvidersLoaded && !features.sourceProvidersError) void retryFeatures();
    },
    { immediate: true, flush: 'sync' },
  );

  function retryFeatures() {
    return features.ensureSourceProviders();
  }

  function selectProvider(name: string) {
    const config = options.getConfig();
    if (!config || name === provider.value?.name) return;
    delete config.repoAlias;
    delete config.username;
    delete config.password;
    config.type = name;
    if (provider.value?.spec === 'bkci_git') config.repoURL = '';
  }

  async function waitForProviders() {
    if (features.sourceProvidersLoaded) return true;
    const currentRevision = revision;
    return (await retryFeatures()) && currentRevision === revision;
  }

  function prepareConfig(): ConnectivityConfig | undefined {
    const config = options.getConfig();
    const type = provider.value?.name;
    if (!active() || !config || !type) return;
    fieldErrors.value = {};
    if (!config.repoURL) {
      fieldErrors.value.repoURL = window.i18n.t('请输入代码仓库地址');
      return;
    }
    return { ...config, repoURL: config.repoURL, type, username: username.value };
  }

  function checkConnectivity(config: ConnectivityConfig) {
    if (status.value === 'success') return Promise.resolve(true);
    if (pending) return pending;

    const currentRevision = revision;
    const { type, repoURL, username, password } = config;
    const params = serializeGitRepository({ type, repoURL, username, password }, features.sourceProviders);
    status.value = 'checking';
    message.value = '';
    pending = (async () => {
      try {
        await CodeRepositoriesService.testCodeRepositoryConnectivity(
          { workspaceID: options.workspace(), ...params },
          { interceptorErr: false },
        );
        if (revision !== currentRevision) return false;
        status.value = 'success';
        return true;
      } catch (error) {
        if (revision !== currentRevision) return false;
        const apiError = error as { error?: { details?: Array<{ message?: string }>; message?: string } };
        status.value = 'error';
        message.value = apiError?.error?.details?.[0]?.message || apiError?.error?.message || window.i18n.t('请求异常');
        return false;
      } finally {
        if (revision === currentRevision) pending = undefined;
      }
    })();
    return pending;
  }

  async function testConnectivity() {
    if (!active() || !(await waitForProviders()) || !showPassword.value) return false;
    if (isSavedRepository.value) await saved.wait();
    const config = prepareConfig();
    return config && showPassword.value ? checkConnectivity(config) : false;
  }

  async function ensureReady() {
    if (!active()) return true;
    if (!(await waitForProviders())) return false;
    if (isSavedRepository.value) await saved.wait();
    const config = prepareConfig();
    if (!config) return false;
    if (!showPassword.value) return true;

    // 仅确认是公开仓库后，才允许同一仓库的空凭据提交。
    if (
      isSavedRepository.value &&
      saved.repository.value?.hasCredential !== false &&
      !config.username &&
      !config.password
    ) {
      fieldErrors.value.username = window.i18n.t('请输入仓库账号');
      return false;
    }
    return checkConnectivity(config);
  }

  onScopeDispose(invalidate);

  return {
    provider,
    showPassword,
    hasSavedCredential,
    username,
    fieldErrors,
    status,
    message,
    featuresLoading,
    featuresError,
    ensureReady,
    testConnectivity,
    invalidate,
    retryFeatures,
    selectProvider,
  };
}

export function useSavedGitRepository(
  workspace: () => string | undefined,
  config: () => GitRepositoryConfig | null | undefined,
) {
  const features = useFrontendFeaturesStore();
  const repository = shallowRef<CodeRepositoryOutput>();
  const provider = computed(() => resolveGitRepositoryProvider(config()?.type, features.sourceProviders));
  let request: Promise<void> | undefined;

  watch(
    [workspace, config, provider],
    ([workspaceID, currentConfig, currentProvider], _, onCleanup) => {
      repository.value = undefined;
      request = undefined;
      const alias = currentConfig?.repoAlias;
      const type = currentProvider?.name;
      if (!workspaceID || !alias || !type || currentProvider.spec !== 'bare_git') return;

      let current = true;
      onCleanup(() => {
        current = false;
      });
      request = findSavedGitRepository(workspaceID, alias, type)
        .then(match => {
          if (current) repository.value = match;
        })
        .catch(() => {
          // 请求层已处理错误。未知的凭据状态不视为公开仓库。
        });
    },
    { immediate: true },
  );

  return { repository, wait: () => request };
}

async function findSavedGitRepository(workspaceID: string, alias: string, type: string) {
  // keyword 是子串搜索且最长 128 字符，仍需用完整的别名匹配分页结果。
  const keyword = Array.from(alias).slice(0, 128).join('');
  const pageSize = 5;
  for (let page = 1; ; page++) {
    const { count, results } = await CodeRepositoriesService.listCodeRepositories({
      workspaceID,
      keyword,
      page,
      pageSize,
    });
    const match = results?.find(item => item.alias === alias && item.type === type);
    if (match || page * pageSize >= (count ?? 0)) return match;
  }
}
