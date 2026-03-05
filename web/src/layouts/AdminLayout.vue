<script setup lang="ts">
import { h, ref, computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { NLayout, NLayoutSider, NLayoutHeader, NLayoutContent, NMenu, NIcon, NButton, NSpace, NText, NDropdown } from 'naive-ui'
import { GridOutline, PeopleOutline, KeyOutline, ListOutline, SettingsOutline, LogOutOutline, GlobeOutline, CubeOutline } from '@vicons/ionicons5'
import { useAuthStore } from '../stores/auth'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { setLanguage, getLanguage } from '../i18n'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const collapsed = ref(false)

function renderIcon(icon: any) {
  return () => h(NIcon, null, { default: () => h(icon) })
}

const menuOptions = computed(() => [
  { label: () => h(RouterLink, { to: '/' }, { default: () => t('nav.dashboard') }), key: 'Dashboard', icon: renderIcon(GridOutline) },
  { label: () => h(RouterLink, { to: '/accounts' }, { default: () => t('nav.accounts') }), key: 'Accounts', icon: renderIcon(PeopleOutline) },
  { label: () => h(RouterLink, { to: '/apikeys' }, { default: () => t('nav.apiKeys') }), key: 'ApiKeys', icon: renderIcon(KeyOutline) },
  { label: () => h(RouterLink, { to: '/logs' }, { default: () => t('nav.logs') }), key: 'Logs', icon: renderIcon(ListOutline) },
  { label: () => h(RouterLink, { to: '/models' }, { default: () => t('nav.models') }), key: 'Models', icon: renderIcon(CubeOutline) },
  { label: () => h(RouterLink, { to: '/settings' }, { default: () => t('nav.settings') }), key: 'Settings', icon: renderIcon(SettingsOutline) },
])

const langOptions = [
  { label: '中文', key: 'zh' },
  { label: 'English', key: 'en' },
]

function handleLangSelect(key: string) {
  setLanguage(key)
}

function handleLogout() {
  auth.logout()
  router.push('/login')
}
</script>

<template>
  <n-layout has-sider style="height: 100vh">
    <n-layout-sider
      bordered
      :width="220"
      :collapsed-width="64"
      show-trigger
      collapse-mode="width"
      v-model:collapsed="collapsed"
      content-style="padding: 0; display: flex; flex-direction: column;"
      :native-scrollbar="false"
      style="background: #fff; border-right: 1px solid #e8e8e8"
    >
      <!-- Logo area -->
      <div class="sidebar-logo" :class="{ collapsed }">
        <template v-if="!collapsed">
          <span class="logo-text">this2api</span>
        </template>
        <template v-else>
          <span class="logo-icon">T</span>
        </template>
      </div>
      <n-menu
        :options="menuOptions"
        :value="route.name as string"
        style="padding-top: 4px"
        :root-indent="20"
        :collapsed="collapsed"
        :collapsed-width="64"
        :collapsed-icon-size="20"
      />
    </n-layout-sider>
    <n-layout>
      <n-layout-header bordered class="app-header">
        <n-space align="center" :size="16">
          <n-dropdown :options="langOptions" @select="handleLangSelect" trigger="click" size="small">
            <n-button text style="font-size: 16px; color: #666">
              <template #icon><n-icon :component="GlobeOutline" /></template>
              {{ getLanguage() === 'zh' ? '中文' : 'EN' }}
            </n-button>
          </n-dropdown>
          <n-text depth="3" style="font-size: 13px">{{ t('common.admin') }}</n-text>
          <n-button text @click="handleLogout" style="color: #999">
            <template #icon><n-icon :component="LogOutOutline" /></template>
          </n-button>
        </n-space>
      </n-layout-header>
      <n-layout-content content-style="padding: 24px; background: #f5f7fa; min-height: calc(100vh - 56px)">
        <router-view />
      </n-layout-content>
    </n-layout>
  </n-layout>
</template>

<style scoped>
.sidebar-logo {
  height: 56px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-bottom: 1px solid #f0f0f0;
  transition: all 0.3s;
}

.logo-text {
  font-size: 20px;
  font-weight: 700;
  color: #2080f0;
  letter-spacing: 0.5px;
}

.logo-icon {
  width: 32px;
  height: 32px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  background: #2080f0;
  color: #fff;
  font-size: 16px;
  font-weight: 700;
}

.app-header {
  height: 56px;
  padding: 0 24px;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  background: #fff;
}
</style>
