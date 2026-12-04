/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed
 * under the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS
 * OF ANY KIND, either express or implied. See the License for the specific language
 * governing permissions and limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */
import { type Locator, type Request, errors, expect } from '@playwright/test';

import AppDetailBase from './app-detail-base.page';

import type { BuilderPipeline, BuilderRepository, BuilderSaveRequest } from '../../data/build-config-data';

type BuilderConfigSourceName = '代码仓库' | '流水线' | '源码仓库' | '镜像仓库';

type BuilderConfigSourceType = 'codeRepository' | 'imageRegistry' | 'pipeline';

/**
 * 构建配置域 Page Object（基本信息页）。
 *
 * 覆盖：构建配置卡片查看态、编辑构建配置 Sideslider
 * （来源切换：代码仓库 / 镜像仓库 / 流水线）、必填校验与保存。
 */
export default class BuildConfigPage extends AppDetailBase {
  private builderConfigInvalidFieldLabel = '';

  private builderConfigInvalidSubmitted = false;

  private builderConfigOriginalDefaultBranch = '';

  private builderConfigOriginalImageRegistryName = '';

  private getBuilderConfigDefaultBranchInput() {
    return this.getBuilderConfigFormItem('默认分支').getByRole('textbox').first();
  }

  private getBuilderConfigFormItem(label: string) {
    return this.getBuilderConfigSideslider()
      .locator(
        `xpath=.//*[contains(@class, "bk-form-label") and normalize-space()="${label}"]/ancestor::*[contains(@class, "bk-form-item")][1]`,
      )
      .first();
  }

  private getBuilderConfigImageRegistryInput() {
    return this.getBuilderConfigFormItem('镜像仓库').getByRole('textbox').first();
  }

  private getBuilderConfigSideslider() {
    return this.page.locator('.bk-sideslider-wrapper, .bk-modal-wrapper').filter({ hasText: '编辑构建配置' }).first();
  }

  private getBuilderConfigSourceButton(name: BuilderConfigSourceName) {
    const slider = this.getBuilderConfigSideslider();
    return slider
      .locator('.bk-radio-button')
      .filter({ hasText: name })
      .or(slider.getByRole('button', { name }))
      .first();
  }

  private getBuilderConfigSourceFormItem() {
    return this.getBuilderConfigFormItem('来源').or(this.getBuilderConfigFormItem('镜像来源')).first();
  }

  private async getBuilderConfigSourceType(): Promise<BuilderConfigSourceType> {
    if (await this.getBuilderConfigSideslider().getByTestId('git-repository-form').isVisible()) {
      return 'codeRepository';
    }
    if (
      await this.getBuilderConfigFormItem('代码库')
        .isVisible()
        .catch(() => false)
    ) {
      return 'codeRepository';
    }
    if (
      await this.getBuilderConfigFormItem('镜像仓库')
        .isVisible()
        .catch(() => false)
    ) {
      return 'imageRegistry';
    }
    if (
      await this.getBuilderConfigSideslider()
        .getByText(/查看操作指引|请先选择流水线|流水线无参数配置|流水线参数配置/)
        .first()
        .isVisible()
        .catch(() => false)
    ) {
      return 'pipeline';
    }

    throw new Error('无法识别当前构建配置来源表单');
  }

  private getBuilderConfigSubmitButton() {
    const slider = this.getBuilderConfigSideslider();
    return slider
      .getByRole('button', { name: '保存' })
      .or(slider.getByRole('button', { name: '确定' }))
      .first();
  }

  private getPipelineParameterField(id: string) {
    const escapedId = id.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    return this.getBuilderConfigFormItem('流水线参数配置')
      .locator('.bk-form-item')
      .filter({ has: this.page.locator('.bk-form-label').filter({ hasText: new RegExp(`^${escapedId}(?:（|\\(|$)`) }) })
      .first();
  }

  private async isBuilderConfigSourceDisabled(name: BuilderConfigSourceName) {
    const slider = this.getBuilderConfigSideslider();
    const radio = slider.getByRole('radio', { name }).first();
    if (await radio.isVisible().catch(() => false)) {
      return radio.isDisabled();
    }

    const button = slider.getByRole('button', { name }).first();
    if (await button.isVisible().catch(() => false)) {
      return button.isDisabled();
    }

    return false;
  }

  private isBuilderSaveRequest(url: string, method: string, appID: string) {
    return method === 'PUT' && new URL(url).pathname.endsWith(`/apps/${encodeURIComponent(appID)}/build-configs`);
  }

  /** 远程搜索完成后再点选，避免选项重绘与点击重叠。 */
  private async selectRemoteBuilderOption(label: string, name: string, endpoint: string) {
    await this.getBuilderConfigFormItem(label).locator('.bk-select').click();
    const popover = this.getVisibleSelectPopover();
    await expect(popover).toBeVisible();
    const [response] = await Promise.all([
      this.page.waitForResponse(result => {
        const url = new URL(result.url());
        return (
          result.request().method() === 'GET' &&
          url.pathname.endsWith(endpoint) &&
          url.searchParams.get('keyword') === name
        );
      }),
      popover.locator('.bk-select-search-input').fill(name),
    ]);
    await this.assertApiResponseOk(response, '搜索构建来源');
    await this.selectOption(name);
  }

  private waitForBuilderConfigSaveResponse() {
    return this.page.waitForResponse(
      response => response.request().method() === 'PUT' && response.url().includes('/build-configs'),
      { timeout: 30000 },
    );
  }

  /** 取消构建配置编辑并处理离开确认 */
  async cancelBuilderConfigEdit() {
    await this.getBuilderConfigSideslider().getByRole('button', { name: '取消' }).click();
    const leaveButton = this.page.getByRole('button', { name: '离开' }).last();
    if (
      await leaveButton.waitFor({ state: 'visible', timeout: 3000 }).then(
        () => true,
        () => false,
      )
    ) {
      await leaveButton.click();
    }
    await this.expectBuilderConfigSidesliderClosed();
  }

  async clearBuilderPipeline() {
    const select = this.getBuilderConfigFormItem('流水线').locator('.bk-select');
    await select.hover();
    await select.locator('.clear-icon').click();
    await expect(this.getBuilderConfigSideslider().getByText('请先选择流水线', { exact: true })).toBeVisible();
  }

  async expectBuilderBranch(value: string) {
    await expect(this.getBuilderConfigDefaultBranchInput()).toHaveValue(value);
  }

  /** 断言构建配置侧栏展示当前来源对应表单 */
  async expectBuilderConfigCurrentSourceFormVisible() {
    const sourceType = await this.getBuilderConfigSourceType();
    if (sourceType === 'codeRepository') {
      const repositoryForm = this.getBuilderConfigSideslider().getByTestId('git-repository-form');
      if (await repositoryForm.isVisible()) {
        await expect(repositoryForm).toContainText(/代码库|代码仓库/);
      } else {
        await this.getBuilderConfigFormItem('代码库').waitFor({ state: 'visible', timeout: 10000 });
      }
      for (const label of ['默认分支', '构建目录', '构建参数', '推荐版本号']) {
        await this.getBuilderConfigFormItem(label).waitFor({ state: 'visible', timeout: 10000 });
      }
      // Helm 仍始终展示 Dockerfile；tRPC 按构建方式在「仓库 Dockerfile」和「平台通用构建」之间切换。
      const buildMode = this.getBuilderConfigFormItem('构建方式');
      if (await buildMode.isVisible().catch(() => false)) {
        const dockerfile = this.getBuilderConfigFormItem('Dockerfile 路径');
        if (!(await dockerfile.isVisible().catch(() => false))) {
          await this.getBuilderConfigFormItem('运行镜像').waitFor({ state: 'visible', timeout: 10000 });
          await this.getBuilderConfigFormItem('产物目录').waitFor({ state: 'visible', timeout: 10000 });
        }
        return;
      }
      await this.getBuilderConfigFormItem('Dockerfile 路径').waitFor({ state: 'visible', timeout: 10000 });
      return;
    }
    if (sourceType === 'imageRegistry') {
      for (const label of ['镜像仓库', '镜像凭证']) {
        await this.getBuilderConfigFormItem(label).waitFor({ state: 'visible', timeout: 10000 });
      }
      return;
    }

    await this.getBuilderConfigFormItem('流水线').waitFor({ state: 'visible', timeout: 10000 });
    await this.getBuilderConfigSideslider()
      .getByText('需要保证流水线会将构建的镜像推送到当前空间的镜像仓库下', { exact: false })
      .waitFor({ state: 'visible', timeout: 10000 });
    await this.getBuilderConfigFormItem('推荐版本号').waitFor({ state: 'visible', timeout: 10000 });
  }

  /** 断言构建配置必填校验可见；无可清空字段的来源只断言当前表单仍可用 */
  async expectBuilderConfigRequiredValidationVisible() {
    if (!this.builderConfigInvalidSubmitted) {
      await this.expectBuilderConfigCurrentSourceFormVisible();
      return;
    }

    const formItem = this.getBuilderConfigFormItem(this.builderConfigInvalidFieldLabel || '默认分支');
    const validation = formItem
      .getByText(/必填|不能为空|required/i)
      .or(formItem.locator('.bk-form-error, .bk-form-error-tips, .bk-form-error-text'))
      .first();
    await validation.waitFor({ state: 'visible', timeout: 10000 });
  }

  /** 断言构建配置保存完成后回到基本信息页 */
  async expectBuilderConfigSaveCompleted() {
    await this.expectBuilderConfigSidesliderClosed();
    await this.expectBuilderConfigSectionVisible();
  }

  /** 断言构建配置区域可见 */
  async expectBuilderConfigSectionVisible() {
    const section = this.getBuildConfigSection();
    await section.waitFor({ state: 'visible', timeout: 15000 });
    await section
      .getByText('来源：', { exact: true })
      .or(section.getByText('应用镜像来源', { exact: false }))
      .first()
      .waitFor({ state: 'visible', timeout: 10000 });
    await section.getByRole('button', { name: '编辑' }).waitFor({ state: 'visible', timeout: 10000 });
  }

  /** 断言编辑构建配置侧栏关闭 */
  async expectBuilderConfigSidesliderClosed() {
    await this.page.waitForSelector('.bk-sideslider .bk-modal-body', { state: 'hidden', timeout: 30000 });
  }

  /** 断言编辑构建配置侧栏可见 */
  async expectBuilderConfigSidesliderVisible() {
    const slider = this.getBuilderConfigSideslider();
    await slider.waitFor({ state: 'visible', timeout: 10000 });
    await this.getBuilderConfigSourceFormItem().waitFor({ state: 'visible', timeout: 10000 });
    if (
      await this.getBuilderConfigSourceButton('代码仓库')
        .isVisible()
        .catch(() => false)
    ) {
      await this.getBuilderConfigSourceButton('代码仓库').waitFor({ state: 'visible', timeout: 10000 });
      await this.getBuilderConfigSourceButton('镜像仓库').waitFor({ state: 'visible', timeout: 10000 });
    } else {
      await this.getBuilderConfigSourceButton('源码仓库').waitFor({ state: 'visible', timeout: 10000 });
      await this.getBuilderConfigSourceButton('流水线').waitFor({ state: 'visible', timeout: 10000 });
    }
    await this.getBuilderConfigSubmitButton().waitFor({ state: 'visible', timeout: 10000 });
    await slider.getByRole('button', { name: '取消' }).waitFor({ state: 'visible', timeout: 10000 });
    await this.expectBuilderConfigCurrentSourceFormVisible();
  }

  /** 从点击前开始记录，并在校验完成后观察请求，确认无效提交未保存。 */
  async expectBuilderValidationWithoutSave(appID: string, field: string, pipelineParameter = false) {
    let saveRequests = 0;
    const recordSaveRequest = (request: Request) => {
      if (this.isBuilderSaveRequest(request.url(), request.method(), appID)) saveRequests++;
    };
    const formItem = pipelineParameter ? this.getPipelineParameterField(field) : this.getBuilderConfigFormItem(field);
    const validation = formItem
      .getByText(/必填|不能为空|required/i)
      .or(formItem.locator('.bk-form-error, .bk-form-error-tips, .bk-form-error-text'))
      .first();
    this.page.on('request', recordSaveRequest);
    try {
      await this.getBuilderConfigSubmitButton().click();
      await expect(validation).toBeVisible();
      await expect(this.getBuilderConfigSideslider()).toBeVisible();
      await this.page
        .waitForRequest(request => this.isBuilderSaveRequest(request.url(), request.method(), appID), { timeout: 750 })
        .catch(error => {
          if (!(error instanceof errors.TimeoutError)) throw error;
        });
      expect(saveRequests, '无效构建配置不应发送保存请求').toBe(0);
    } finally {
      this.page.off('request', recordSaveRequest);
    }
  }

  async expectPipelineFieldsHidden(ids: string[]) {
    for (const id of ids) {
      await expect(this.getPipelineParameterField(id)).toBeHidden();
    }
  }

  async expectPipelineValues(pipeline: BuilderPipeline, params: Record<string, string>) {
    if (!pipeline.variables.length) {
      await expect(this.getBuilderConfigFormItem('流水线参数配置')).toBeHidden();
      await expect(this.getBuilderConfigSideslider().getByText('流水线无参数配置', { exact: true })).toBeVisible();
      return;
    }
    for (const variable of pipeline.variables) {
      await expect(this.getPipelineParameterField(variable.id).getByRole('textbox')).toHaveValue(params[variable.id]);
    }
  }

  async expectSavedBuilderValues(expected: BuilderSaveRequest, pipeline?: BuilderPipeline) {
    expect(await this.getBuilderConfigSourceType()).toBe(expected.sourceType);
    if (expected.sourceType === 'pipeline') {
      if (!pipeline) throw new Error('流水线回显检查缺少参数定义');
      await expect(this.getBuilderConfigFormItem('流水线').locator('.bk-select')).toContainText(pipeline.name);
      await this.expectPipelineValues(pipeline, expected.pipeline!.params ?? {});
      return;
    }
    const repository = expected.codeRepo!;
    await expect(this.getBuilderConfigFormItem('代码库')).toContainText(repository.repoURL!);
    for (const [label, value] of [
      ['默认分支', repository.defaultBranch],
      ['构建目录', repository.sourceDir],
      ['Dockerfile 路径', repository.dockerfile],
    ]) {
      await expect(this.getBuilderConfigFormItem(label!).getByRole('textbox')).toHaveValue(value!);
    }
  }

  async fillPipelineValue(id: string, value: string) {
    await this.getPipelineParameterField(id).getByRole('textbox').fill(value);
  }

  async fillPipelineValues(params: Record<string, string>) {
    for (const [id, value] of Object.entries(params)) {
      await this.fillPipelineValue(id, value);
    }
  }

  /** 获取构建配置卡片（BkmsContent 包裹块） */
  getBuildConfigSection(): Locator {
    return this.page.locator('.bkms-content').filter({ hasText: '构建配置' }).first();
  }

  /** 进入基本信息页（基本信息 = 二级菜单 key: info） */
  async gotoBaseInfo() {
    await this.gotoMenu('info');
    await this.expectBuilderConfigSectionVisible();
  }

  /** 打开编辑构建配置侧栏 */
  async openBuilderConfigSideslider() {
    this.builderConfigInvalidSubmitted = false;
    this.builderConfigInvalidFieldLabel = '';
    this.builderConfigOriginalDefaultBranch = '';
    this.builderConfigOriginalImageRegistryName = '';
    await this.getBuildConfigSection().getByRole('button', { name: '编辑' }).click();
    await this.waitForSideslider();
    await this.expectBuilderConfigSidesliderVisible();
  }

  async openHelmChartConfigSideslider() {
    await this.page
      .locator('.bkms-content')
      .filter({ hasText: 'Helm chart 配置' })
      .getByRole('button', { name: '编辑' })
      .click();
    await expect(this.page.getByText('编辑 Helm chart 配置', { exact: true })).toBeVisible();
  }

  async reloadBaseInfo() {
    await this.page.reload({ waitUntil: 'domcontentloaded' });
    await this.expectBuilderConfigSectionVisible();
  }

  async saveBuilderConfigAndExpectRequest(appID: string, expected: BuilderSaveRequest) {
    const [response] = await Promise.all([
      this.page.waitForResponse(result => this.isBuilderSaveRequest(result.url(), result.request().method(), appID)),
      this.getBuilderConfigSubmitButton().click(),
    ]);
    const body = response.request().postDataJSON();
    expect(body, '构建配置保存请求与表单不一致').toMatchObject(expected);
    if (expected.pipeline) {
      expect(body.pipeline.params, '流水线参数不能残留旧字段').toEqual(expected.pipeline.params);
    }
    await this.assertApiResponseOk(response, '保存构建配置');
    await this.expectBuilderConfigSaveCompleted();
  }

  /** 保存当前有效构建配置，并等待保存接口成功 */
  async saveValidBuilderConfig() {
    if (this.builderConfigInvalidSubmitted) {
      const sourceType = await this.getBuilderConfigSourceType();
      if (sourceType === 'codeRepository') {
        const input = this.getBuilderConfigDefaultBranchInput();
        await input.click({ clickCount: 3 });
        await input.fill(this.builderConfigOriginalDefaultBranch);
        await expect(input).toHaveValue(this.builderConfigOriginalDefaultBranch, { timeout: 10000 });
      } else if (sourceType === 'imageRegistry') {
        const input = this.getBuilderConfigImageRegistryInput();
        await input.click({ clickCount: 3 });
        await input.fill(this.builderConfigOriginalImageRegistryName);
        await expect(input).toHaveValue(this.builderConfigOriginalImageRegistryName, { timeout: 10000 });
      }
    }

    const responsePromise = this.waitForBuilderConfigSaveResponse();
    await this.getBuilderConfigSubmitButton().click();
    await this.assertApiResponseOk(await responsePromise, '保存构建配置');
    await this.expectBuilderConfigSidesliderClosed();
    await this.expectBuilderConfigSectionVisible();
  }

  async selectBuilderPipeline(pipeline: BuilderPipeline) {
    const responsePromise = this.page.waitForResponse(
      response =>
        response.request().method() === 'GET' &&
        new URL(response.url()).pathname.endsWith(`/bkci-pipelines/${encodeURIComponent(pipeline.id)}/variables`),
    );
    const [response] = await Promise.all([
      responsePromise,
      this.selectRemoteBuilderOption('流水线', pipeline.name, '/bkci-pipelines'),
    ]);
    await this.assertApiResponseOk(response, '获取流水线参数');
    await expect(this.getBuilderConfigFormItem('流水线').locator('.bk-select')).toContainText(pipeline.name);
  }

  async selectBuilderRepository(repository: BuilderRepository) {
    await this.selectRemoteBuilderOption('代码库', repository.url, '/bkci-git-projects');
    await expect(this.getBuilderConfigFormItem('代码库')).toContainText(repository.url);
  }

  /** 明确选择来源，同时检查非当前来源的表单已经卸载。 */
  async selectBuilderSource(source: 'codeRepository' | 'pipeline') {
    await this.getBuilderConfigSourceButton(source === 'pipeline' ? '流水线' : '源码仓库').click();
    await this.expectBuilderConfigCurrentSourceFormVisible();
    await expect(this.getBuilderConfigFormItem(source === 'pipeline' ? '代码库' : '流水线')).toBeHidden();
  }

  /** 提交无效构建配置。按当前来源清空一个必填字段；无可清空字段的来源保持当前有效表单 */
  async submitInvalidBuilderConfig() {
    this.builderConfigInvalidSubmitted = false;
    this.builderConfigInvalidFieldLabel = '';
    const sourceType = await this.getBuilderConfigSourceType();

    if (sourceType === 'codeRepository') {
      const input = this.getBuilderConfigDefaultBranchInput();
      this.builderConfigOriginalDefaultBranch = await input.inputValue();
      this.builderConfigInvalidFieldLabel = '默认分支';
      await input.click({ clickCount: 3 });
      await input.fill('');
    } else if (sourceType === 'imageRegistry') {
      const input = this.getBuilderConfigImageRegistryInput();
      this.builderConfigOriginalImageRegistryName = await input.inputValue();
      this.builderConfigInvalidFieldLabel = '镜像仓库';
      await input.click({ clickCount: 3 });
      await input.fill('');
    } else {
      await this.expectBuilderConfigCurrentSourceFormVisible();
      return false;
    }

    await this.getBuilderConfigSubmitButton().click();
    this.builderConfigInvalidSubmitted = true;
    return true;
  }

  /** 切换构建配置来源，并等待目标表单渲染 */
  async switchBuilderConfigSource() {
    const sourceType = await this.getBuilderConfigSourceType();
    if (sourceType === 'codeRepository') {
      const imageRegistryButton = this.getBuilderConfigSourceButton('镜像仓库');
      if (await imageRegistryButton.isVisible().catch(() => false)) {
        await imageRegistryButton.click();
        await this.getBuilderConfigFormItem('镜像仓库').waitFor({ state: 'visible', timeout: 10000 });
        return;
      }

      await this.getBuilderConfigSourceButton('流水线').click();
      await this.getBuilderConfigFormItem('流水线').waitFor({ state: 'visible', timeout: 10000 });
      return;
    }

    const repoButton =
      sourceType === 'imageRegistry'
        ? this.getBuilderConfigSourceButton('代码仓库')
        : this.getBuilderConfigSourceButton('源码仓库');
    if (await this.isBuilderConfigSourceDisabled(sourceType === 'imageRegistry' ? '代码仓库' : '源码仓库')) {
      await this.expectBuilderConfigCurrentSourceFormVisible();
      return;
    }

    await repoButton.click();
    await this.getBuilderConfigFormItem('代码库').waitFor({ state: 'visible', timeout: 10000 });
  }
}
