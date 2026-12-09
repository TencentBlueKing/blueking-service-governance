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
/**
 * 场景级测试：环境变量可编辑表格（路径清单见 docs/vitest/guides/TEST_SCENARIOS_ROUTES.md S4）
 *
 * 覆盖两组用户可感知行为：只读态渲染 / 点击编辑进入编辑态，以及组件自身的提交锁——
 * 请求在途时重复回车、改 key 再回车、在途禁用保存，请求结束（成功/失败/校验不通过）后都能再次提交。
 * 「删除确认浮层」jsdom 下不渲染，见文件末注释。
 *
 * 说明：表格本体为 vxe（@blueking/table），沿用 S14 沉淀的 stub 与垫片（见 test/helpers/mock-table.ts）；
 * 被 stub 的是单元格绘制，行内操作（编辑/删除确认）仍为真实行为。
 */
import { type Component, type PropType, defineComponent, h, ref } from 'vue';

import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/vue';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';

import { i18nGlobalMocks } from '../helpers/mock-i18n';
import { installVxeShims } from '../helpers/mock-table';

type VariablePayload = {
  description: string;
  isSensitive: boolean;
  key: string;
  value?: string;
};

const harness = vi.hoisted(() => ({
  list: [{ id: '1', key: 'APP_NAME', value: 'demo', description: '应用名', isSensitive: false }] as {
    description: string;
    id: string;
    isSensitive: boolean;
    key: string;
    value: string;
  }[],
}));

beforeAll(() => {
  installVxeShims();
});

vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('@blueking/table', async () => (await import('../helpers/mock-table')).tableMockFactory());

beforeEach(() => {
  vi.clearAllMocks();
  harness.list = [{ id: '1', key: 'APP_NAME', value: 'demo', description: '应用名', isSensitive: false }];
});

async function enterEditMode() {
  await userEvent.click(await screen.findByText('编辑'));
  return screen.findByDisplayValue('APP_NAME');
}

async function loadTable() {
  const { default: editableVariableTable } = await import('~/components/editable-variable-table/index.vue');
  const component: Component = editableVariableTable;
  return component;
}

function pressEnter(input: Element) {
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
}

async function renderTable(
  handlers: {
    createRow?: (payload: VariablePayload) => Promise<void> | void;
    updateRow?: (payload: VariablePayload, original: VariablePayload) => Promise<void> | void;
  } = {},
) {
  return render(await loadTable(), {
    props: {
      list: harness.list,
      createRow: handlers.createRow ?? vi.fn(),
      updateRow: handlers.updateRow ?? vi.fn(),
    },
    global: { mocks: i18nGlobalMocks },
  });
}

/** 新增行入口在父级（addVariable 由 ref 调用），用最小宿主复刻这条链路 */
async function renderTableWithAddRow(createRow: (payload: VariablePayload) => Promise<void> | void) {
  const component = await loadTable();
  const harnessView = defineComponent({
    props: { list: { type: Array as PropType<VariablePayload[]>, required: true } },
    setup(harnessProps) {
      const tableRef = ref<{ addVariable: () => void }>();
      return () =>
        h('div', [
          h('button', { onClick: () => tableRef.value?.addVariable() }, 'add-row'),
          h(component, { ref: tableRef, list: harnessProps.list, createRow }),
        ]);
    },
  });
  return render(harnessView, { props: { list: harness.list }, global: { mocks: i18nGlobalMocks } });
}

describe('环境变量表格：行内编辑与删除确认', () => {
  it('当传入变量列表时，应以只读态展示变量内容', async () => {
    await renderTable();
    await waitFor(() => expect(screen.getByText('APP_NAME')).toBeInTheDocument());
    expect(screen.getByText('demo')).toBeInTheDocument();
  });

  it('当用户点击编辑时，该行应进入可编辑状态', async () => {
    await renderTable();
    await enterEditMode();
    // 进入编辑态后 key 由文本变为输入框
    expect(screen.getByDisplayValue('APP_NAME')).toBeInTheDocument();
  });

  it('当连续按两次回车时，该行只提交一次', async () => {
    const save = vi.fn().mockResolvedValue(undefined);
    await renderTable({ updateRow: save });
    const keyInput = await enterEditMode();

    pressEnter(keyInput);
    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));

    // 再等一拍，确认第二次回车没有迟到地补发一次提交
    await new Promise(resolve => setTimeout(resolve, 100));
    expect(save).toHaveBeenCalledTimes(1);
  });

  it('当上次提交成功后，该行应能再次提交', async () => {
    const save = vi.fn().mockResolvedValue(undefined);
    await renderTable({ updateRow: save });
    const keyInput = await enterEditMode();

    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));

    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
  });

  it('当上次提交失败后，该行应能再次提交', async () => {
    const save = vi.fn().mockRejectedValueOnce(new Error('update failed')).mockResolvedValue(undefined);
    await renderTable({ updateRow: save });
    const keyInput = await enterEditMode();

    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));

    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
  });

  it('当校验不通过后，补齐必填项应能再次提交', async () => {
    const save = vi.fn();
    await renderTable({ updateRow: save });
    const keyInput = await enterEditMode();

    await userEvent.clear(keyInput);
    pressEnter(keyInput);
    await waitFor(() => expect(document.querySelector('.bk-form-error-tips')).toBeTruthy());
    expect(save).not.toHaveBeenCalled();

    await userEvent.type(keyInput, 'APP_NAME');
    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  });

  it('当请求在途时，保存按钮应禁用，返回后恢复', async () => {
    let finishSave: () => void = () => {};
    const save = vi.fn(
      () =>
        new Promise<void>(resolve => {
          finishSave = resolve;
        }),
    );
    await renderTable({ updateRow: save });
    const keyInput = await enterEditMode();

    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled();

    finishSave();
    await waitFor(() => expect(screen.getByRole('button', { name: '保存' })).toBeEnabled());
  });

  it('当新增行连续按两次回车时，只新增一次', async () => {
    const save = vi.fn();
    await renderTableWithAddRow(save);

    await userEvent.click(await screen.findByText('add-row'));
    await waitFor(() => expect(document.activeElement).toBeInstanceOf(HTMLInputElement));
    const keyInput = document.activeElement as HTMLInputElement;

    await userEvent.type(keyInput, 'NEW_KEY');
    pressEnter(keyInput);
    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  });

  it('当新增请求在途时修改 key 再回车，仍只提交一次', async () => {
    let finishSave: () => void = () => {};
    const save = vi.fn(
      () =>
        new Promise<void>(resolve => {
          finishSave = resolve;
        }),
    );
    await renderTableWithAddRow(save);

    await userEvent.click(await screen.findByText('add-row'));
    await waitFor(() => expect(document.activeElement).toBeInstanceOf(HTMLInputElement));
    const keyInput = document.activeElement as HTMLInputElement;

    await userEvent.type(keyInput, 'KEY_A');
    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));

    // 首次请求还没返回就改 key，锁按行而不是按 key，第二次提交应被忽略
    await userEvent.clear(keyInput);
    await userEvent.type(keyInput, 'KEY_B');
    pressEnter(keyInput);
    await new Promise(resolve => setTimeout(resolve, 100));
    expect(save).toHaveBeenCalledTimes(1);

    finishSave();
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  });

  it('当新增失败后，后续列表刷新不应丢掉未保存的行', async () => {
    const save = vi.fn().mockRejectedValueOnce(new Error('create failed')).mockResolvedValueOnce(undefined);
    const view = await renderTableWithAddRow(save);

    await userEvent.click(await screen.findByText('add-row'));
    await waitFor(() => expect(document.activeElement).toBeInstanceOf(HTMLInputElement));
    const keyInput = document.activeElement as HTMLInputElement;
    await userEvent.type(keyInput, 'KEY_A');
    pressEnter(keyInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));

    // 模拟失败后任意一次列表刷新（搜索、其他行操作）：未保存的新增行应仍在编辑态
    await view.rerender({ list: [{ ...harness.list[0] }] });
    const againInput = await screen.findByDisplayValue('KEY_A');
    pressEnter(againInput);
    await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
  });

  // 未覆盖：点击删除后的确认浮层。
  // 原因：PopConfirm 浮层在 jsdom 下不渲染，点击后查不到确认文案；若断言「点击后未立即删除」
  // 会因浮层根本不出而变成恒真断言，故不写。
});
