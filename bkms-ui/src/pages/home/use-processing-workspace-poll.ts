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

import { onScopeDispose, watch } from 'vue';

import { Message } from 'bkui-vue';
import { i18n } from '~/modules/i18n';
import { useSpaceStore } from '~/stores/space';

const POLL_INTERVAL = 5000;

interface ProcessingWorkspacePollOptions {
  /** 有空间从初始化中变为可进入后调用，参数是刚完成的空间 ID。 */
  onReady?: (completedIds: string[]) => Promise<unknown>;
  /** 重新拉取空间列表。调用方负责带上当前筛选条件。 */
  reload: () => Promise<unknown>;
}

/**
 * 存在初始化中的空间时，每 5 秒刷新一次。
 * 某个空间变为可进入后提示并触发 onReady；全部完成后停止。
 */
export function useProcessingWorkspacePoll(options: ProcessingWorkspacePollOptions) {
  const spaceStore = useSpaceStore();
  let timer: ReturnType<typeof setTimeout> | undefined;
  let refreshing = false;
  let disposed = false;

  function hasProcessing() {
    return spaceStore.list.some(item => item.state === spaceStore.spaceState.Processing);
  }

  function stop() {
    if (timer === undefined) return;
    clearTimeout(timer);
    timer = undefined;
  }

  function schedule() {
    stop();
    if (disposed || !hasProcessing() || refreshing) return;
    timer = setTimeout(() => {
      timer = undefined;
      void refresh();
    }, POLL_INTERVAL);
  }

  async function refresh() {
    if (disposed || refreshing) return;
    refreshing = true;
    stop();
    const before = new Map(
      spaceStore.list.flatMap(item =>
        item.state === spaceStore.spaceState.Processing && item.id
          ? [[item.id, item.displayName || item.id] as const]
          : [],
      ),
    );
    try {
      await options.reload();
      if (disposed) return;
      const completed = [...before.entries()].filter(([id]) => {
        const current = spaceStore.list.find(item => item.id === id);
        return current?.state === spaceStore.spaceState.Ready;
      });
      completed.forEach(([, name]) => {
        Message({
          theme: 'success',
          message: i18n.global.t('{0} 已完成初始化，可以开始使用', [name]),
        });
      });
      if (completed.length) await options.onReady?.(completed.map(([id]) => id));
    } catch {
      // 列表保留由 store 负责；轮询失败不中断后续调度，也不误报完成。
    } finally {
      refreshing = false;
      if (!disposed) schedule();
    }
  }

  watch(
    () => spaceStore.list.map(item => `${item.id ?? ''}:${item.state ?? ''}`).join('|'),
    () => schedule(),
    { immediate: true },
  );

  onScopeDispose(() => {
    disposed = true;
    stop();
  });
}
