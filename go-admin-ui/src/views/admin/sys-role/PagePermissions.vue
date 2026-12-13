<template>
  <div class="permission-pages">
    <div class="pages-toolbar">
      <div class="pages-title">
        <strong>{{ $t('admin.sysRole.menuPermission') }}</strong>
        <span>{{ $t('admin.sysRole.selectedPageCount', { count: modelValue.length }) }}</span>
      </div>
      <el-input
        v-model="query"
        class="page-search"
        :placeholder="$t('admin.sysRole.searchPages')"
        :aria-label="$t('admin.sysRole.searchPages')"
        clearable
        @keydown.enter.prevent
      >
        <template #prefix><i class="ri-search-line" aria-hidden="true" /></template>
      </el-input>
    </div>
    <div v-if="visibleGroups.length" class="page-groups">
      <section v-for="group in visibleGroups" :key="group.id" class="page-group" :aria-label="group.title">
        <header>
          <div class="group-title">
            <span>{{ group.title }}</span>
            <small>{{ group.checked }} / {{ group.pages.length }}</small>
          </div>
          <el-checkbox
            v-if="!readonly"
            :model-value="group.checked === group.pages.length"
            :indeterminate="group.checked > 0 && group.checked < group.pages.length"
            :disabled="disabled"
            @change="toggle(group.pages, !!$event)"
          >{{ $t(keyword ? 'admin.sysRole.matchAll' : 'admin.sysRole.groupAll') }}</el-checkbox>
        </header>
        <div class="page-options">
          <el-checkbox
            v-for="page in group.pages"
            :key="page.id"
            :model-value="selected.has(page.id)"
            :disabled="readonly || disabled"
            class="page-option"
            :data-page-id="page.id"
            @change="toggle([page], !!$event)"
          >{{ page.title }}</el-checkbox>
        </div>
      </section>
    </div>
    <el-empty v-else :description="$t('common.empty')" :image-size="64" />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import type { PageGroup, PermissionPage } from './permission-pages'

const props = defineProps<{
  groups: PageGroup[]
  modelValue: number[]
  readonly: boolean
  disabled: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [ids: number[]] }>()
const query = ref('')
const keyword = computed(() => query.value.trim().toLowerCase())
const selected = computed(() => new Set(props.modelValue))
const visibleGroups = computed(() => props.groups.map(group => {
  const pages = group.title.toLowerCase().includes(keyword.value)
    ? group.pages
    : group.pages.filter(page => page.title.toLowerCase().includes(keyword.value))
  return { ...group, pages, checked: pages.filter(page => selected.value.has(page.id)).length }
}).filter(group => group.pages.length))

function toggle(pages: PermissionPage[], check: boolean) {
  if (props.readonly || props.disabled) return
  const ids = new Set(selected.value)
  for (const page of pages) {
    if (check) ids.add(page.id)
    else ids.delete(page.id)
  }
  emit('update:modelValue', [...ids])
}
</script>

<style scoped lang="scss">
.pages-toolbar, .pages-title, .group-title, .page-group header {
  display: flex;
  align-items: center;
  gap: 10px;
}
.pages-toolbar, .page-group header { justify-content: space-between; flex-wrap: wrap; }
.pages-toolbar { margin-bottom: 12px; }
.pages-title strong { color: var(--ga-text-1); font-size: 15px; font-weight: 600; }
.pages-title span, .group-title small { color: var(--ga-text-3); font-size: 12px; font-variant-numeric: tabular-nums; }
.page-search { width: min(100%, 220px); }
.page-groups { border: 1px solid var(--ga-border-light); border-radius: 9px; overflow: hidden; }
.page-group + .page-group { border-top: 1px solid var(--ga-border-light); }
.page-group header { padding: 6px 16px; min-height: 40px; background: var(--ga-bg-subtle); }
.group-title { color: var(--ga-text-1); font-weight: 600; font-size: 13px; }
.group-title small { font-weight: 400; }
.page-group header .el-checkbox { height: 26px; margin: 0; }
.page-group header :deep(.el-checkbox__label) { font-size: 12px; }
.page-options {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, max(175px, (100% - 48px) / 5)), 1fr));
  gap: 4px 12px;
  padding: 10px;
}
.page-option.el-checkbox {
  margin: 0;
  min-width: 0;
  height: auto;
  min-height: 34px;
  padding: 6px;
  border-radius: 5px;
  white-space: normal;
  overflow-wrap: anywhere;
}
.page-option:not(.is-disabled):hover { background: var(--el-color-primary-light-9); }
.page-option.is-disabled :deep(.el-checkbox__label) { color: var(--ga-text-2); }
.page-option.is-disabled.is-checked :deep(.el-checkbox__inner) {
  background-color: var(--el-color-primary-light-3);
  border-color: var(--el-color-primary-light-3);
  &::after { border-color: var(--el-color-white); }
}
@media (max-width: 600px) {
  .page-search { width: 100%; }
  .page-options { grid-template-columns: repeat(auto-fill, minmax(min(123px, 100%), 1fr)); gap: 4px; padding: 6px; }
  .page-group header { padding: 6px 12px; }
}
</style>
