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

import type { Page, Request, Route } from '@playwright/test';

export const GIT_TEST_SPACE = 'git-credentials-test';
export const GIT_TEST_APP = 'git-credentials-app';
export const GIT_TEST_REPO = 'https://git.example.com/team/service.git';
export const GIT_TEST_CHART_REPO = 'https://git.example.com/team/chart.git';
export const GIT_TEST_USERNAME = 'repository-user';
export const GIT_TEST_CHART_USERNAME = 'chart-repository-user';
export const GIT_TEST_PASSWORD = 'example-test-password';
export const GIT_SAVED_ALIAS = 'git:server/saved-service';
export const GIT_BARE_PROVIDER = { name: 'Git', spec: 'bare_git', displayName: '社区 Git' };
export const GIT_OAUTH_PROVIDER = { name: 'TGit', spec: 'bkci_git', displayName: '工蜂Git' };

type GitCredentialsMockState = {
  app: ReturnType<typeof mockGitApp>;
  checks: { password?: string; repoURL: string; type: string; username?: string }[];
  creates: Record<string, unknown>[];
  failedRepoURL: string;
  failureMessage: string;
  oauthRequests: number;
  refs: string[];
  repositoryQueries: URLSearchParams[];
  saves: Record<string, unknown>[];
  unexpectedWrites: string[];
};

type GitMockEnv = {
  providers: (typeof GIT_BARE_PROVIDER)[];
  savedUsernames: Map<string, string>;
  state: GitCredentialsMockState;
  withoutOAuthProjects?: boolean;
  workspace: { bkSystems: Record<string, never>; displayName: string; id: string; state: string };
};

type GitMockHandler = (incoming: GitMockRoute, env: GitMockEnv) => Promise<boolean>;

type GitMockRoute = {
  apiPath: string;
  method: string;
  pathname: string;
  request: Request;
  route: Route;
  url: URL;
};

type RepoConfig = {
  defaultBranch: string;
  dockerBuildArgs: Record<string, string>;
  dockerfile: string;
  imageBuildMode: string;
  password?: string;
  repoAlias: string;
  repoURL: string;
  sourceDir: string;
  type: string;
  username?: string;
};

const CREATE_APP_PATHS = [`/workspaces/${GIT_TEST_SPACE}/apps`, `/workspaces/${GIT_TEST_SPACE}/bkmsapps`];

/** 全部业务请求均由 mock 响应，保存和检测不会访问真实后端。 */
export async function installGitCredentialsMocks(
  page: Page,
  options: {
    appType?: 'helm' | 'trpc';
    providers?: (typeof GIT_BARE_PROVIDER)[];
    publicBuildRepo?: boolean;
    savedProvider?: string;
    withoutOAuthProjects?: boolean;
  } = {},
) {
  const {
    appType,
    providers = [GIT_BARE_PROVIDER],
    publicBuildRepo,
    savedProvider = 'Git',
    withoutOAuthProjects,
  } = options;
  const savedUsernames = new Map([[GIT_TEST_CHART_REPO, GIT_TEST_CHART_USERNAME]]);
  if (!publicBuildRepo) savedUsernames.set(GIT_TEST_REPO, GIT_TEST_USERNAME);
  const env: GitMockEnv = {
    state: {
      app: mockGitApp(appType, savedProvider),
      checks: [],
      saves: [],
      creates: [],
      refs: [],
      repositoryQueries: [],
      oauthRequests: 0,
      failedRepoURL: '',
      failureMessage: '仓库账号或密码不正确，无法访问该代码库',
      unexpectedWrites: [],
    },
    savedUsernames,
    providers,
    workspace: { id: GIT_TEST_SPACE, displayName: 'Git credentials test', state: 'Ready', bkSystems: {} },
    withoutOAuthProjects,
  };
  await page.route('**/*', route => dispatchGitCredentialMock(route, env));
  return env.state;
}

async function dispatchGitCredentialMock(route: Route, env: GitMockEnv) {
  const request = route.request();
  if (!['xhr', 'fetch', 'eventsource'].includes(request.resourceType())) {
    await route.continue();
    return;
  }
  const url = new URL(request.url());
  const pathname = url.pathname;
  const apiPath = pathname.includes('/bkms-server') ? pathname.split('/bkms-server')[1] : pathname;
  const incoming = { route, request, url, pathname, apiPath, method: request.method() };
  for (const handle of gitCredentialMockHandlers) {
    if (await handle(incoming, env)) return;
  }
}

function isMethodPath(method: string, apiPath: string, expectedMethod: string, expectedPath: string) {
  return method === expectedMethod && apiPath === expectedPath;
}

const gitCredentialMockHandlers: GitMockHandler[] = [
  handleAccountInfo,
  handleSourceProviders,
  handleFrontendFeatures,
  handleWorkspaces,
  handleWorkspace,
  handleRuntimeDefinitions,
  handleAutoIdSuffix,
  handleWorkspaceApps,
  handleApp,
  handleRuntimeMods,
  handleBuilds,
  handleRecommendedTag,
  handleCodeRepositories,
  handleConnectivityTest,
  handleBuildConfigs,
  handleHelmSpec,
  handleCreateApp,
  handleBkciRepositories,
  handleBkciGitProjects,
  handleBkciOauthUrl,
  handleGenericGet,
  handleUnexpectedWrite,
];

function connectivityFailureMessage(passwordWithoutAccount: boolean, cannotReusePassword: boolean, env: GitMockEnv) {
  if (passwordWithoutAccount) return '填写密码时需要填写仓库账号';
  if (cannotReusePassword) return '填写或修改仓库账号时需要填写仓库密码';
  return env.state.failureMessage;
}

async function fulfill(route: Route, data: unknown) {
  await route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({ status: 0, code: 0, data }),
  });
}

async function handleAccountInfo(incoming: GitMockRoute) {
  if (!incoming.pathname.endsWith('/simple_account/info')) return false;
  await incoming.route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({ status: 0, code: 0, user_id: 'git-test-user' }),
  });
  return true;
}

async function handleApp(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', `/apps/${GIT_TEST_APP}`)) return false;
  await fulfill(incoming.route, env.state.app);
  return true;
}

async function handleAutoIdSuffix(incoming: GitMockRoute) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', '/apps/auto-id-suffix')) return false;
  await incoming.route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({ status: 0, suffix: '-test', data: { suffix: '-test' } }),
  });
  return true;
}

async function handleBkciGitProjects(incoming: GitMockRoute, env: GitMockEnv) {
  if (incoming.method !== 'GET' || !incoming.apiPath.endsWith('/bkci-git-projects')) return false;
  env.state.oauthRequests += 1;
  await fulfill(
    incoming.route,
    env.withoutOAuthProjects ? [] : [{ id: 1, alias: 'tgit:team/service', url: GIT_TEST_REPO, name: 'service' }],
  );
  return true;
}

async function handleBkciOauthUrl(incoming: GitMockRoute, env: GitMockEnv) {
  if (incoming.method !== 'GET' || !incoming.apiPath.endsWith('/bkci-oauth-url')) return false;
  env.state.oauthRequests += 1;
  await fulfill(incoming.route, 'https://git.example.com/oauth/authorize');
  return true;
}

async function handleBkciRepositories(incoming: GitMockRoute, env: GitMockEnv) {
  if (incoming.method !== 'GET' || !incoming.apiPath.includes('/bkci-repositories/')) return false;
  env.state.refs.push(incoming.request.url());
  await fulfill(incoming.route, [{ name: 'main' }, { name: 'v1.0.0' }]);
  return true;
}

async function handleBuildConfigs(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'PUT', `/apps/${GIT_TEST_APP}/build-configs`)) return false;
  const body = incoming.request.postDataJSON();
  env.state.saves.push(body);
  if (body.codeRepo) {
    const repo = { ...body.codeRepo };
    if (repo.username) env.savedUsernames.set(repo.repoURL, repo.username);
    else env.savedUsernames.delete(repo.repoURL);
    delete repo.password;
    delete repo.username;
    env.state.app.buildConfig.repoBuildConfig = {
      ...env.state.app.buildConfig.repoBuildConfig,
      ...repo,
      repoAlias: repo.type === 'Git' ? GIT_SAVED_ALIAS : repo.repoAlias,
    };
  }
  await fulfill(incoming.route, {});
  return true;
}

async function handleBuilds(incoming: GitMockRoute) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', `/apps/${GIT_TEST_APP}/builds`)) return false;
  await fulfill(incoming.route, { count: 0, results: [] });
  return true;
}

async function handleCodeRepositories(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', `/workspaces/${GIT_TEST_SPACE}/code-repositories`)) {
    return false;
  }
  env.state.repositoryQueries.push(incoming.url.searchParams);
  const keyword = (incoming.url.searchParams.get('keyword') ?? '').toLowerCase();
  const page = Number(incoming.url.searchParams.get('page'));
  const pageSize = Number(incoming.url.searchParams.get('pageSize'));
  const repos = [env.state.app.buildConfig.repoBuildConfig, env.state.app.helmSpec.helmSource.gitRepoConfig];
  await fulfill(incoming.route, listSavedRepositories(repos, env.savedUsernames, keyword, page, pageSize));
  return true;
}

async function handleConnectivityTest(incoming: GitMockRoute, env: GitMockEnv) {
  const path = `/workspaces/${GIT_TEST_SPACE}/code-repositories/connectivity-test`;
  if (!isMethodPath(incoming.method, incoming.apiPath, 'POST', path)) return false;
  const body = incoming.request.postDataJSON();
  env.state.checks.push(body);
  const cannotReusePassword = body.username && !body.password && env.savedUsernames.get(body.repoURL) !== body.username;
  const passwordWithoutAccount = body.password && !body.username;
  if (body.repoURL === env.state.failedRepoURL || cannotReusePassword || passwordWithoutAccount) {
    await incoming.route.fulfill({
      status: 400,
      contentType: 'application/json',
      body: JSON.stringify({
        error: {
          message: '请求参数错误',
          details: [{ message: connectivityFailureMessage(passwordWithoutAccount, cannotReusePassword, env) }],
        },
      }),
    });
    return true;
  }
  await fulfill(incoming.route, {});
  return true;
}

async function handleCreateApp(incoming: GitMockRoute, env: GitMockEnv) {
  if (incoming.method !== 'POST' || !CREATE_APP_PATHS.includes(incoming.apiPath)) return false;
  env.state.creates.push(incoming.request.postDataJSON());
  await fulfill(incoming.route, { id: GIT_TEST_APP, name: GIT_TEST_APP, type: env.state.app.type });
  return true;
}

async function handleFrontendFeatures(incoming: GitMockRoute) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', '/frontend-features')) return false;
  await fulfill(incoming.route, {});
  return true;
}

async function handleGenericGet(incoming: GitMockRoute) {
  if (incoming.method !== 'GET') return false;
  await fulfill(incoming.route, incoming.apiPath.endsWith('/cfg-switches') ? {} : []);
  return true;
}

async function handleHelmSpec(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'PUT', `/apps/${GIT_TEST_APP}/helm-spec`)) return false;
  const body = incoming.request.postDataJSON();
  env.state.saves.push(body);
  const repo = body.helmSpec?.helmSource?.gitRepoConfig;
  if (repo) {
    const fields = { ...repo };
    if (fields.username) env.savedUsernames.set(fields.repoURL, fields.username);
    else env.savedUsernames.delete(fields.repoURL);
    delete fields.password;
    delete fields.username;
    env.state.app.helmSpec.helmSource.gitRepoConfig = {
      ...env.state.app.helmSpec.helmSource.gitRepoConfig,
      ...fields,
      repoAlias: fields.type === 'Git' ? 'git:server/saved-chart' : fields.repoAlias,
    };
  }
  await fulfill(incoming.route, {});
  return true;
}

async function handleRecommendedTag(incoming: GitMockRoute) {
  if (incoming.method !== 'GET' || !incoming.apiPath.endsWith('/recommended-image-tag')) return false;
  await fulfill(incoming.route, 'git-test-tag');
  return true;
}

async function handleRuntimeDefinitions(incoming: GitMockRoute) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', '/app-runtime-definitions')) return false;
  await fulfill(incoming.route, {
    frameworks: [
      { name: 'trpc', supportedLanguages: ['go'] },
      { name: 'taf', supportedLanguages: ['cpp'] },
      { name: 'blank', supportedLanguages: ['go'] },
    ],
    matrix: [mockAppRuntime('trpc', 'go'), mockAppRuntime('taf', 'cpp'), mockAppRuntime('blank', 'go')],
  });
  return true;
}

async function handleRuntimeMods(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', `/apps/${GIT_TEST_APP}/runtime-mods`)) return false;
  await fulfill(incoming.route, mockAppRuntime(env.state.app.framework, env.state.app.language));
  return true;
}

async function handleSourceProviders(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', '/code-repositories/source-providers')) return false;
  await fulfill(incoming.route, env.providers);
  return true;
}

async function handleUnexpectedWrite(incoming: GitMockRoute, env: GitMockEnv) {
  env.state.unexpectedWrites.push(`${incoming.method} ${incoming.apiPath}`);
  await incoming.route.fulfill({
    status: 400,
    contentType: 'application/json',
    body: JSON.stringify({ error: { message: 'Unexpected write blocked by Git credential test' } }),
  });
  return true;
}

async function handleWorkspace(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', `/workspaces/${GIT_TEST_SPACE}`)) return false;
  await fulfill(incoming.route, env.workspace);
  return true;
}

async function handleWorkspaceApps(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', `/workspaces/${GIT_TEST_SPACE}/apps`)) return false;
  await fulfill(incoming.route, [env.state.app]);
  return true;
}

async function handleWorkspaces(incoming: GitMockRoute, env: GitMockEnv) {
  if (!isMethodPath(incoming.method, incoming.apiPath, 'GET', '/workspaces')) return false;
  await fulfill(incoming.route, [env.workspace]);
  return true;
}

function listSavedRepositories(
  repos: RepoConfig[],
  savedUsernames: Map<string, string>,
  keyword: string,
  page: number,
  pageSize: number,
) {
  const results = repos
    .filter(repo => repo.type === 'Git' && repo.repoURL)
    .flatMap(repo => savedRepositoryRows(repo, savedUsernames))
    .filter(repo => matchesRepositoryKeyword(repo, keyword));
  return { count: results.length, results: results.slice((page - 1) * pageSize, page * pageSize) };
}

function matchesRepositoryKeyword(repo: { alias: string; url: string }, keyword: string) {
  return repo.alias.toLowerCase().includes(keyword) || repo.url.toLowerCase().includes(keyword);
}

function mockAppRuntime(framework: string, language: string) {
  return {
    type: 'bkmsApp',
    framework,
    language,
    schemaVersion: 1,
    mods: {
      frameworkFile: { supported: framework !== 'blank', props: { format: framework === 'taf' ? 'taf' : 'yaml' } },
      platformBuild: { supported: false },
    },
  };
}

function mockGitApp(type: 'helm' | 'trpc' = 'trpc', provider = 'Git') {
  const repoConfig: RepoConfig = {
    defaultBranch: 'main',
    dockerBuildArgs: {},
    dockerfile: 'Dockerfile',
    imageBuildMode: 'repositoryDockerfile',
    repoAlias: provider === 'Git' ? 'git:team/service' : 'tgit:team/service',
    repoURL: GIT_TEST_REPO,
    sourceDir: '.',
    type: provider,
  };
  return {
    id: GIT_TEST_APP,
    name: GIT_TEST_APP,
    type,
    framework: type === 'trpc' ? 'trpc' : '',
    language: type === 'trpc' ? 'go' : '',
    workspaceID: GIT_TEST_SPACE,
    visibleEnvNames: [],
    appModelSpec: { command: [], args: [], envVars: [] },
    buildConfig: { sourceType: 'codeRepository', repoBuildConfig: repoConfig },
    helmSpec: {
      helmSource: {
        repoType: 'GitRepo',
        valueFiles: ['values.yaml'],
        gitRepoConfig: {
          ...repoConfig,
          repoURL: GIT_TEST_CHART_REPO,
          repoAlias: provider === 'Git' ? 'git:team/chart' : 'tgit:team/chart',
          revision: 'main',
        },
      },
    },
  };
}

function savedRepositoryRows(repo: RepoConfig, savedUsernames: Map<string, string>) {
  const username = savedUsernames.get(repo.repoURL);
  const row = { alias: repo.repoAlias, url: repo.repoURL, type: repo.type, kind: 'managed' };
  return [
    { ...row, alias: `${row.alias}-mirror`, hasCredential: true, username: 'mirror-user' },
    { ...row, hasCredential: Boolean(username), username },
  ];
}
