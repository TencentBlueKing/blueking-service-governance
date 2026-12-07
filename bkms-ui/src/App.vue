<!--
 - TencentBlueKing is pleased to support the open source community by making
 - 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 - Copyright (C) Tencent. All rights reserved.
 - Licensed under the MIT License (the "License"); you may not use this file except
 - in compliance with the License. You may obtain a copy of the License at
 -
 -  http://opensource.org/licenses/MIT
 -
 - Unless required by applicable law or agreed to in writing, software distributed under
 - the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 - either express or implied. See the License for the specific language governing permissions and
 - limitations under the License.
 -
 - We undertake not to change the open source license (MIT license) applicable
 - to the current version of the project delivered to anyone in the future.
-->

<template>
  <!-- 设计工具 iframe：跳过全局导航与通知条，避免双层 header -->
  <RouterView v-if="isDesignerFrame" />
  <div
    v-else
    class="flex flex-col h-full flex-nowrap"
    :class="{ 'is-english': isEnglish }"
  >
    <NoticeComponent
      :api-url="bkNoticeApiUrl"
      :headers-fn="getNoticeRequestHeaders"
      @show-alert-change="handleShowAlertChange"
    />
    <Navigation
      :class="['flex-1', isNoticeShow ? '!h-[calc(100vh-40px)]' : '']"
      navigation-type="top-bottom"
      :need-menu="false"
    >
      <template #side-header>
        <img
          alt="logo"
          class="mr-[10px] cursor-pointer"
          height="28"
          src="@/assets/logo.png"
          width="28"
          @click="handleGotoHome"
        />
        <span
          class="text-[16px] bkms-text-inverse font-bold cursor-pointer"
          @click="handleGotoHome"
          >{{ t('蓝鲸服务治理') }}</span
        >
        <template v-if="!isGlobalRoute">
          <Divider
            class="h-[14px] !mx-[12px]"
            color="var(--bkms-neutral-2)"
            direction="vertical"
            type="solid"
          />
          <SpaceSelector />
        </template>
      </template>
      <template #header>
        <FlexRow class="w-full text-bkms-navy-4 text-[14px]">
          <template #left>
            <span
              v-if="!isGlobalRoute"
              class="flex items-center text-[14px]"
            >
              <RouterLink
                v-for="item in navList"
                :key="item.name"
                :class="[
                  'bkms-nav-item',
                  {
                    'bkms-active-nav': item.id === route.meta.menuId,
                  },
                ]"
                :to="{ name: item.name, params: item.params }"
              >
                {{ $t(item.title) }}
              </RouterLink>
            </span>
          </template>
          <template #right>
            <div class="flex items-center">
              <LanguageSwitcher />
              <UserInfo />
            </div>
          </template>
        </FlexRow>
      </template>
      <RouterView :key="spaceStore.routeViewKey" />
    </Navigation>
  </div>
  <!-- 权限弹窗 -->
  <ApplyPerm ref="applyPermRef" />
</template>

<script setup lang="ts">
  import { computed, onBeforeMount, ref, watch } from 'vue';

  import NoticeComponent from '@blueking/notice-component';
  import { useHead } from '@vueuse/head';
  import { Divider, Navigation } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import ApplyPerm from '~/components/apply-perm.vue';
  import { useEventBus } from '~/composables/use-event-bus';
  import { useLanguage } from '~/composables/use-language';
  import usePlatform from '~/composables/use-platform';
  // import { useTheme } from '~/composables/use-theme';
  import { useFrontendFeaturesStore } from '~/stores/frontend-features';
  import { useUserStore } from '~/stores/user';

  import { getNavList } from './composables/use-menu';
  import SpaceSelector from './pages/home/space-selector.vue';
  import { useSpaceStore } from './stores/space';

  import '@blueking/notice-component/dist/style.css';

  const { t } = useI18n();
  const { isEnglish } = useLanguage();

  // 多主题：顶栏切换入口已移除，切换逻辑暂不启用
  // const { isDark, toggleTheme } = useTheme();

  // 路由信息
  const route = useRoute();
  const router = useRouter();

  // 用户store
  const userStore = useUserStore();
  // 空间相关全局store
  const spaceStore = useSpaceStore();
  // 前端功能开关store
  const frontendFeaturesStore = useFrontendFeaturesStore();

  // 通知组件apiUrl
  const bkNoticeApiUrl = computed(() => {
    const env = import.meta.env.BK_NODE_ENV === 'production' ? 'prod' : 'stage';
    const template = import.meta.env.BK_API_URL_TMPL || '';
    if (!template) return '';
    return template.includes('{api_name}')
      ? `${template.replace('{api_name}', 'bk-notice')}/${env}/apigw/v1/get_user_announcement?platform=bkms`
      : template;
  });

  const isNoticeShow = ref(false);

  // 公告网关按租户校验。社区版用户属于 system 等租户时，缺 X-Bk-Tenant-Id 会返回 CROSS_TENANT_FORBIDDEN。
  function getNoticeRequestHeaders() {
    const tenantId = userStore.tenantId;
    return tenantId ? { 'X-Bk-Tenant-Id': tenantId } : undefined;
  }

  // 蓝鲸平台相关配置hook
  const { platformConfig, getPlatformInfo } = usePlatform();
  const appName = computed(() => platformConfig.i18n.productName);

  // iframe 首次加载时 route.name 尚未 resolve，先按 router history 的同步位置判断，避免全局 header 一闪而过。
  // 用 history.location 而非 window.location.hash：SSR/memory history 下同样可用，语义也跟路由一致。
  const isDesignerFrameLocation = () => /^\/__designer-frame(?:[/?]|$)/.test(router.options.history.location);
  const isDesignerFrame = computed(() => isDesignerFrameLocation() || route?.name === 'designerFrame');
  // 首页、平台管理和设计工具不展示空间选择器及空间导航
  const isGlobalRoute = computed(
    () =>
      route?.name === 'home' ||
      route?.name === 'spaceList' ||
      route?.name === 'designer' ||
      route.meta.menuId === 'PLATFORM',
  );

  // 一级导航列表
  const navList = getNavList();

  // 跳转首页
  function handleGotoHome() {
    spaceStore.updateCurrentSpace('');
    router.push({
      name: 'home',
    });
  }

  // 权限弹窗
  const applyPermRef = ref<InstanceType<typeof ApplyPerm> | null>(null);
  const { on } = useEventBus();
  on('show-apply-perm-modal', data => {
    if (!data) return;
    applyPermRef.value?.show(data);
  });

  function handleShowAlertChange(isShow: boolean) {
    isNoticeShow.value = isShow;
  }

  // 路径上空间切换时更新全局缓存
  watch(
    () => route.params?.space,
    () => {
      spaceStore.updateCurrentSpace(route.params?.space as string);
      if (route.params?.space) {
        spaceStore.refreshRouteViewKey();
      }
    },
  );

  // 设置title
  watch(appName, () => {
    // https://github.com/vueuse/head
    useHead({
      title: appName.value,
      meta: [
        {
          name: 'description',
          content: '',
        },
      ],
      link: [
        {
          rel: 'icon',
          type: 'image/svg+xml',
          href: () => '/favicon.svg',
        },
      ],
    });
  });

  onBeforeMount(() => {
    // 刷新或直接打开空间页时，路由上的 space 不会再次变化，上面的 watch 不会执行。
    // 这里只在全局空间还是空时补上，不重建 RouterView，避免把正在填写的页面状态清掉。
    const space = route.params?.space;
    if (typeof space === 'string' && space && !spaceStore.currentSpace) {
      spaceStore.updateCurrentSpace(space);
    }
    // 只有 iframe 跳过启动期请求：frame 的请求已由 main.ts 提前打桩，且无真实 user/角色。
    // 外壳仍渲染完整 header（logo / 用户菜单），必须保留真实请求——onBeforeMount 只在 App
    // 挂载时跑一次，若外壳也跳过，点 logo 或浏览器前进/后退回到业务页后，
    // 平台配置 / 角色 / 工作空间列表就永远不会补发（标题不更新、hasPlatformRole 恒 false）。
    if (isDesignerFrame.value) return;
    spaceStore.handleGetWorkspaceList();
    getPlatformInfo();
    userStore.getRoleInfo();
    frontendFeaturesStore.getFrontendFeatures();
  });
</script>
<style lang="postcss" scoped>
  /* 仅作用于顶栏 logo/空间选择区域；勿命中 left-right 侧栏 title，否则 flex-basis 会变成高度 */
  :deep(.bk-navigation-header .bk-navigation-title) {
    flex: 0 0 360px;
  }

  .is-english :deep(.bk-navigation-header .bk-navigation-title) {
    flex: 0 0 390px;
  }
</style>
