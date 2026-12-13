<template>
  <div :class="{ 'has-logo': showLogo }" :inert="mobileDrawerClosed ? true : undefined">
    <logo v-if="showLogo" :collapse="isCollapsed" />
    <el-scrollbar wrap-class="scrollbar-wrapper">
      <nav :aria-label="t('layout.sidebar.navigation')">
        <el-menu
          :default-active="activePath"
          :collapse="isCollapsed"
          :collapse-transition="false"
          router
        >
          <sidebar-item
            v-for="route in permission.sidebarRouters"
            :key="route.path"
            :item="route"
            :active-path="activePath"
          />
        </el-menu>
      </nav>
    </el-scrollbar>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { usePermissionStore } from '@/stores/permission'
import { useSettingsStore } from '@/stores/settings'
import Logo from './Logo.vue'
import SidebarItem from './SidebarItem.vue'

defineOptions({ name: 'MainSidebar' })

const app = useAppStore()
const permission = usePermissionStore()
const settings = useSettingsStore()
const route = useRoute()
const { t } = useI18n()

const showLogo = computed(() => settings.sidebarLogo)
const mobileDrawerClosed = computed(() => app.device === 'mobile' && !app.sidebar.opened)
const isCollapsed = computed(() => app.device !== 'mobile' && !app.sidebar.opened)
const activePath = computed(() => typeof route.meta.activeMenu === 'string' ? route.meta.activeMenu : route.path)
</script>
