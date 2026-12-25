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

import { computed, onScopeDispose, reactive, ref, watch } from 'vue';

import { ApiServerService } from '~/api/modules/bkmsserver';
import { AppSpecService, DeployService, GpaService } from '~/api/modules/v1';
import { isFederationEnv } from '~/composables/use-is-federation-env';
import { useAppDetail } from '~/stores/app-detail';

import { useEnvVarPrecheck } from './use-env-var-precheck';
import { useFederationResourcePrecheck } from './use-federation-resource-precheck';

import type { FederationResourceMismatch } from './use-federation-resource-precheck';
import type {
  CrossEnvDeployCheckEnvResult,
  CrossEnvDeployOutputObj,
  DeployPreCheckOutput,
  UpdateMode,
} from '~/@types/v1/deploy';
import type { EnvOutput } from '~/@types/v1/env';
import type { GPAConfigOutputObj } from '~/@types/v1/gpa';

export interface CrossEnvDeployRow {
  check?: CrossEnvDeployCheckEnvResult;
  config: DeployPreCheckOutput;
  env: EnvOutput;
  error?: string;
  initialized: boolean;
  initialReplicas?: number;
  loading: boolean;
  mismatches: FederationResourceMismatch[];
  scaler?: GPAConfigOutputObj | null;
}

/** 多环境侧栏独立保存目标与检查结果，不修改部署页面的环境选择。 */
export function useCrossEnvDeploy(options: {
  active: () => boolean;
  getEnvs: () => EnvOutput[];
  /** 面板内连续选择时暂缓请求，关闭后只预检新增环境。 */
  selectingEnvs?: () => boolean;
}) {
  const appDetailStore = useAppDetail();
  const envPrecheck = useEnvVarPrecheck();
  const { collectMismatches } = useFederationResourcePrecheck();
  const form = reactive<{
    envNames: string[];
    imageTag: string;
    replicas: Record<string, number | undefined>;
    updateContent: UpdateMode;
  }>({
    envNames: [],
    imageTag: '',
    replicas: {},
    updateContent: 'full',
  });
  const rowMap = ref<Record<string, CrossEnvDeployRow>>({});
  const checking = ref(false);
  const submitting = ref(false);
  const validatingImage = ref(false);
  const result = ref<CrossEnvDeployOutputObj>();
  // 重试会缩减表单目标，关闭侧栏时仍需同步本次操作实际提交过的全部环境。
  const submittedEnvNames = ref<string[]>([]);
  const hasSuccessfulSubmission = ref(false);
  // 预检与镜像资格校验独立失效，只接收当前轮次且侧栏仍打开时返回的结果。
  let checkRun = 0;
  let imageRun = 0;
  // 记录已预检范围，环境增减时复用未变化目标的结果。
  let precheckScopeValid = false;
  let precheckedAppID = '';
  let precheckedMode: '' | UpdateMode = '';
  let precheckedEnvNames = new Set<string>();
  let wasSelectingEnvs = false;

  const rows = computed(() =>
    form.envNames.map(name => rowMap.value[name]).filter((row): row is CrossEnvDeployRow => !!row),
  );
  // 镜像查询环境随预检一起更新，选择面板内连续勾选不触发镜像请求。
  const imageEnv = ref<EnvOutput>();
  const hasProductionTarget = computed(() => imageEnv.value?.type === 'production');

  function blockingReasons(row: CrossEnvDeployRow): string[] {
    const reasons: string[] = [];
    if (row.error) reasons.push(row.error);
    if (row.check?.deployable === false && row.check.error?.message) reasons.push(row.check.error.message);
    if (row.mismatches.length) reasons.push(window.i18n.t('联邦集群资源规格不一致'));
    if (row.config.missingRequiredClusterAddons?.length) reasons.push(window.i18n.t('缺少必选集群组件'));
    if (row.config.unsupportedComponents?.length) reasons.push(window.i18n.t('沿用来源环境不支持组件'));
    return reasons;
  }

  const blockedRows = computed(() => rows.value.filter(row => blockingReasons(row).length > 0));
  // 同时存在阻断与变量警告的环境只归入阻断组，避免分组和统计重复计数。
  const warningRows = computed(() =>
    rows.value.filter(row => blockingReasons(row).length === 0 && !!row.config.undefinedVars?.length),
  );

  function syncRows() {
    for (const envName of form.envNames) {
      const env = options.getEnvs().find(item => item.name === envName);
      if (!env) continue;
      if (rowMap.value[envName]) {
        rowMap.value[envName].env = env;
      } else {
        rowMap.value[envName] = { config: {}, env, initialized: false, loading: true, mismatches: [] };
      }
    }
  }

  function syncImageEnv() {
    // 混选时使用生产环境的镜像候选，沿用其晋级限制。
    const targets = rows.value;
    imageEnv.value = targets.find(row => row.env.type === 'production')?.env || targets[0]?.env;
  }

  function pruneRemovedTargets() {
    const selected = new Set(form.envNames);
    for (const envName of Object.keys(rowMap.value)) {
      if (!selected.has(envName)) delete rowMap.value[envName];
    }
    for (const envName of Object.keys(form.replicas)) {
      if (!selected.has(envName)) delete form.replicas[envName];
    }
    for (const envName of [...precheckedEnvNames]) {
      if (!selected.has(envName)) precheckedEnvNames.delete(envName);
    }
  }

  function pendingEnvNames() {
    return form.envNames.filter(envName => !precheckedEnvNames.has(envName));
  }

  function needsFullPrecheck() {
    return !precheckScopeValid || precheckedAppID !== appDetailStore.appID || precheckedMode !== form.updateContent;
  }

  function reset(envNames: string[]) {
    checkRun += 1;
    imageRun += 1;
    precheckScopeValid = false;
    precheckedAppID = '';
    precheckedMode = '';
    precheckedEnvNames = new Set();
    wasSelectingEnvs = false;
    rowMap.value = {};
    imageEnv.value = undefined;
    result.value = undefined;
    submittedEnvNames.value = [];
    hasSuccessfulSubmission.value = false;
    checking.value = false;
    validatingImage.value = false;
    Object.assign(form, { envNames: [...envNames], imageTag: '', replicas: {}, updateContent: 'full' });
    syncRows();
  }

  async function runPrecheck(pendingNames?: string[]): Promise<boolean> {
    const run = ++checkRun;
    const appID = appDetailStore.appID;
    const mode = form.updateContent;
    const incremental = Array.isArray(pendingNames);
    syncRows();
    pruneRemovedTargets();
    const targets = incremental ? rows.value.filter(row => pendingNames.includes(row.env.name!)) : [...rows.value];
    syncImageEnv();
    precheckScopeValid = true;
    precheckedAppID = appID;
    precheckedMode = mode;
    if (incremental) {
      for (const envName of pendingNames) precheckedEnvNames.add(envName);
    } else {
      precheckedEnvNames = new Set(form.envNames);
    }
    const isCurrent = () => run === checkRun && appID === appDetailStore.appID && options.active();
    checking.value = targets.length > 0;
    for (const row of targets) {
      row.loading = true;
      row.error = undefined;
      row.config = {};
      row.mismatches = [];
      row.check = undefined;
    }
    if (!targets.length) {
      checking.value = false;
      return false;
    }

    try {
      const checks = await DeployService.checkCrossEnvDeploy({
        appID,
        envNames: targets.map(row => row.env.name!),
        updateContent: mode,
      });
      if (!isCurrent()) return false;
      await Promise.all(
        targets.map(async row => {
          row.check = checks.results?.find(item => item.envName === row.env.name);
          if (!row.check) {
            row.error = window.i18n.t('部署预检失败，请重新预检');
            row.loading = false;
            return;
          }
          if (!row.check.deployable || mode === 'image') {
            // 仅更新镜像仍检查部署资格，但不检查配置、联邦规格和实例数。
            row.loading = false;
            return;
          }
          try {
            const [spec, scaler, config] = await Promise.all([
              AppSpecService.getEnvEffectiveAppSpecResources({ appID, envName: row.env.name! }),
              // 未配置或查询失败时，与单环境表单一样沿用手动实例数。
              GpaService.getAppEnvGPAConfig({ appID, envName: row.env.name! }, { interceptorErr: false }).catch(
                () => null,
              ),
              envPrecheck.check(row.env.name!),
            ]);
            if (!isCurrent()) return;
            row.config = config;
            row.scaler = scaler;
            row.mismatches = isFederationEnv(row.env) ? collectMismatches(spec) : [];
            if (!row.initialized) {
              // 生效实例数只作首次默认值，重新预检不覆盖用户已编辑的数量。
              row.initialReplicas =
                Number.isInteger(spec.replicas) && Number(spec.replicas) > 0 ? spec.replicas : undefined;
              row.initialized = true;
            }
          } catch (error) {
            if (!isCurrent()) return;
            row.error = (error as Error).message || window.i18n.t('部署预检失败，请重新预检');
          } finally {
            if (isCurrent()) row.loading = false;
          }
        }),
      );
      return isCurrent() && blockedRows.value.length === 0;
    } catch (error) {
      if (isCurrent()) {
        for (const row of targets) {
          row.error = (error as Error).message || window.i18n.t('部署预检失败，请重新预检');
          row.loading = false;
        }
      }
      return false;
    } finally {
      if (isCurrent()) checking.value = false;
    }
  }

  async function refreshPrecheck(): Promise<boolean> {
    return runPrecheck();
  }

  function removeTargets(envNames: string[]) {
    const removed = new Set(envNames);
    form.envNames = form.envNames.filter(name => !removed.has(name));
  }

  function applyReplicas(replicas: number) {
    // 自动扩缩容环境的数量由伸缩策略管理，批量设置只作用于手动环境。
    for (const row of rows.value) {
      if (!row.scaler?.enabled) form.replicas[row.env.name!] = replicas;
    }
  }

  function getReplicas(row: CrossEnvDeployRow) {
    const name = row.env.name!;
    // 先读取字段以订阅首次编辑新增的键，确保箭头增减立即更新输入框。
    const replicas = form.replicas[name];
    // 显式清空也是用户输入，不能用默认实例数替代，否则会绕过必填校验。
    return Object.hasOwn(form.replicas, name) ? replicas : row.initialReplicas;
  }

  async function submit() {
    if (checking.value || validatingImage.value || submitting.value || !rows.value.length || blockedRows.value.length)
      return;
    submitting.value = true;
    const appID = appDetailStore.appID;
    try {
      // 切换更新方式保留表单值，但仅提交当前方式需要的字段；自动扩缩容不提交实例数。
      const targets = rows.value.map(row => ({
        envName: row.env.name!,
        ...(form.updateContent === 'image' || row.scaler?.enabled ? {} : { replicas: getReplicas(row) }),
      }));
      submittedEnvNames.value = [...new Set([...submittedEnvNames.value, ...targets.map(target => target.envName)])];
      const response = await DeployService.createCrossEnvDeploy({
        appID,
        updateContent: form.updateContent,
        ...(form.updateContent === 'config' ? {} : { imageTag: form.imageTag }),
        targets,
      });
      if (appID !== appDetailStore.appID || !options.active()) return;
      // 此处是部署发起结果，Pod 的后续部署状态仍由实例列表更新。
      result.value = response;
      hasSuccessfulSubmission.value ||= !!response.results?.some(item => item.success);
      return response;
    } finally {
      submitting.value = false;
    }
  }

  function retryFailed() {
    const failedNames = result.value?.results?.filter(item => !item.success).map(item => item.envName!) || [];
    // 只缩减目标，保留更新方式、镜像和实例数；退出结果页后由 watch 重新预检。
    precheckScopeValid = false;
    result.value = undefined;
    form.envNames = failedNames;
  }

  // 只有加入生产目标会收紧镜像候选；保留仍已晋级的 Tag，不因换环境或切模式一律清空。
  watch(hasProductionTarget, async (hasProduction, previous) => {
    const run = ++imageRun;
    validatingImage.value = false;
    if (!hasProduction || previous || !form.imageTag) return;
    const appID = appDetailStore.appID;
    const tag = form.imageTag;
    const envName = imageEnv.value?.name;
    if (!envName) return;
    validatingImage.value = true;
    try {
      let page = 1;
      let found = false;
      let count = 0;
      do {
        const images = await ApiServerService.ListDeployableImageTags({
          appID,
          envName,
          keyword: tag,
          page,
          pageSize: 100,
        });
        if (run !== imageRun || appID !== appDetailStore.appID || !options.active()) return;
        found = !!images.results?.some(image => image.tag === tag);
        count = Number(images.count || 0);
        if (found || !images.results?.length) break;
        page += 1;
      } while ((page - 1) * 100 < count);
      if (!found && form.imageTag === tag && hasProductionTarget.value) form.imageTag = '';
    } catch (error) {
      console.warn(error);
    } finally {
      if (run === imageRun) validatingImage.value = false;
    }
  });

  watch(
    [
      options.active,
      options.getEnvs,
      () => appDetailStore.appID,
      () => form.updateContent,
      () => form.envNames.join('\0'),
      () => !!result.value,
      () => options.selectingEnvs?.(),
    ],
    () => {
      const selecting = !!options.selectingEnvs?.();
      const panelJustClosed = wasSelectingEnvs && !selecting;
      wasSelectingEnvs = selecting;
      if (options.active() && !result.value) {
        syncRows();
        // 勾选时只同步目标展示；关闭面板后仅预检新增环境，未变化目标复用已有结果。
        if (selecting) return;
        pruneRemovedTargets();
        if (needsFullPrecheck()) {
          void runPrecheck();
          return;
        }
        const pending = pendingEnvNames();
        if (!pending.length) {
          syncImageEnv();
          if (panelJustClosed) checking.value = false;
          return;
        }
        void runPrecheck(pending);
      } else {
        checkRun += 1;
        checking.value = false;
      }
    },
  );
  onScopeDispose(() => {
    checkRun += 1;
    imageRun += 1;
  });

  return {
    applyReplicas,
    blockedRows,
    blockingReasons,
    checking,
    form,
    getReplicas,
    hasSuccessfulSubmission,
    imageEnv,
    refreshPrecheck,
    removeTargets,
    reset,
    result,
    retryFailed,
    rows,
    submit,
    submittedEnvNames,
    submitting,
    validatingImage,
    warningRows,
  };
}
