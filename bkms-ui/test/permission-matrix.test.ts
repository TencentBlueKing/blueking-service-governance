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

import { mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PERMISSION_LIST } from '~/common/permissions';
import PermissionMatrix from '~/pages/basic/member/role/permission-matrix.vue';

import type { Wrapper } from '@vue/test-utils';

vi.mock('@blueking/table', async () => {
  const { TableColumnStub, TableStub } = await import('./helpers/mock-table');
  return { Table: TableStub, TableColumn: TableColumnStub };
});

/** 接口下发的权限清单。内置权限模型是固定说明，不随它变化 */
const spaceRolesMock = vi.hoisted(() => ({ permissions: [] as string[] }));
vi.mock('~/stores/space-roles', () => ({ useSpaceRolesStore: () => spaceRolesMock }));

vi.mock('bkui-vue/lib/icon', async () => {
  const { defineComponent, h } = await import('vue');
  const icon = (name: string) =>
    defineComponent({
      name,
      props: {
        fill: { type: String, default: '' },
        height: { type: Number, default: 0 },
        width: { type: Number, default: 0 },
      },
      setup(props) {
        return () => h('i', { 'data-testid': name, 'data-fill': props.fill });
      },
    });
  return { Done: icon('done-icon'), Error: icon('error-icon') };
});

function renderMatrix(): Wrapper {
  return mount(PermissionMatrix, { global: { mocks: { $t: (key: string) => key } } });
}

function rowsOf(wrapper: Wrapper) {
  return wrapper.findAll('[data-testid="table-row"]');
}

describe('builtin permission matrix', () => {
  beforeEach(() => {
    spaceRolesMock.permissions = [];
  });

  it('shows the whole model even when the backend returns no permission items', () => {
    const wrapper = renderMatrix();
    const rows = rowsOf(wrapper);
    expect(rows).toHaveLength(PERMISSION_LIST.length);
    expect(rows[0].text()).toContain(PERMISSION_LIST[0].operation);
    expect(rows[rows.length - 1].text()).toContain(PERMISSION_LIST[PERMISSION_LIST.length - 1].operation);
  });

  it('does not trim rows down to the permissions the backend happens to return', () => {
    spaceRolesMock.permissions = ['env.deploy'];
    const rows = rowsOf(renderMatrix());
    expect(rows).toHaveLength(PERMISSION_LIST.length);
    expect(rows.map((row: { text: () => string }) => row.text()).join('')).toContain('删除空间');
    expect(rows.map((row: { text: () => string }) => row.text()).join('')).toContain('成员与角色管理');
    expect(rows.map((row: { text: () => string }) => row.text()).join('')).not.toContain('创建空间');
  });

  it('renders the four builtin roles for every item', () => {
    const rows = rowsOf(renderMatrix());
    for (const row of rows) {
      expect(row.findAll('i[data-testid="done-icon"], i[data-testid="error-icon"]')).toHaveLength(4);
    }
  });

  it('orders operations consistently with the role drawer reading order', () => {
    const rows = rowsOf(renderMatrix()).map((row: { text: () => string }) => row.text());
    const ops = [
      '查看空间',
      '编辑空间',
      '删除空间',
      '成员与角色管理',
      '查看应用',
      '创建应用',
      '编辑应用',
      '删除应用',
      '查看环境',
      '查看观测数据',
      '部署到环境',
      '创建环境',
      '编辑环境',
      '删除环境',
    ];
    expect(rows).toHaveLength(ops.length);
    ops.forEach((op, index) => {
      expect(rows[index]).toContain(op);
    });
  });
});
