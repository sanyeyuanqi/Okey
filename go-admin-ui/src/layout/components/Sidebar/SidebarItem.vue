<template>
  <template v-if="!item.hidden">
    <el-menu-item-group
      v-if="children.length && !item.meta?.sidebarEntry"
      :title="title"
      :class="{ 'sidebar-group--untitled': !title }"
    >
      <sidebar-item
        v-for="child in children"
        :key="child.path"
        :item="child"
        :base-path="menuPath"
        :fallback-icon="item.meta?.icon || fallbackIcon"
        :active-path="activePath"
      />
    </el-menu-item-group>
    <template v-else-if="title && !item.meta?.menuGroup">
      <li v-if="isExternal(menuPath)" role="none">
        <a
          :href="menuPath"
          :title="title"
          :aria-label="title"
          target="_blank"
          rel="noopener noreferrer"
          class="el-menu-item sidebar-external-link"
          role="menuitem"
        >
          <svg-icon :icon-class="icon" aria-hidden="true" />
          <span class="menu-title">{{ title }}</span>
        </a>
      </li>
      <el-menu-item
        v-else
        :index="menuPath"
        :aria-label="title"
        :aria-current="activePath === menuPath ? 'page' : undefined"
        tabindex="0"
        @keydown.enter.self.prevent="activate"
        @keydown.space.self.prevent="activate"
      >
        <svg-icon :icon-class="icon" aria-hidden="true" />
        <template #title>
          <span class="menu-title" :title="title">{{ title }}</span>
        </template>
      </el-menu-item>
    </template>
  </template>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { routeTitle } from '@/lang/backend'
import { resolveChildPath } from '@/utils/route'
import { isExternal } from '@/utils/validate'

defineOptions({ name: 'SidebarItem' })

interface MenuRoute {
  path: string
  name?: unknown
  hidden?: boolean
  meta?: { title?: unknown, titleKey?: unknown, icon?: string, menuGroup?: boolean, sidebarEntry?: boolean }
  children?: MenuRoute[]
}

const props = withDefaults(defineProps<{
  item: MenuRoute
  basePath?: string
  fallbackIcon?: string
  activePath?: string
}>(), { basePath: '', fallbackIcon: 'list', activePath: '' })
const { t } = useI18n()

const children = computed(() => (props.item.children ?? []).filter(child => !child.hidden))
const menuPath = computed(() => {
  if (isExternal(props.item.path)) return props.item.path
  if (isExternal(props.basePath)) return props.basePath
  return resolveChildPath(props.basePath, props.item.path)
})
const title = computed(() => {
  const label = routeTitle(props.item)
  if (!label && props.item.path === '/' && children.value.some(child => child.name === 'Dashboard')) {
    return t('layout.sidebar.overview')
  }
  return label
})
const icon = computed(() => props.item.meta?.icon || props.fallbackIcon)

function activate(event: KeyboardEvent) {
  (event.currentTarget as HTMLElement).click()
}
</script>
