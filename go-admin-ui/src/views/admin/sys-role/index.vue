<template>
  <PageContainer card class="roles-page">
    <header class="roles-header">
      <div><h2>{{ $t('admin.sysRole.title') }}</h2><p>{{ $t('admin.sysRole.description') }}</p></div>
      <div class="roles-header-actions">
        <el-button :loading="listLoading" :disabled="roleActionBusy" @click="refreshRoles">
          <i class="ri-refresh-line" aria-hidden="true" />{{ $t('common.refresh') }}
        </el-button>
        <el-button v-if="canCreate" type="primary" :disabled="roleActionBusy" @click="openCreateRole">
          {{ $t('admin.sysRole.create') }}
        </el-button>
      </div>
    </header>
    <el-alert v-if="listError" type="error" :closable="false" :title="$t('admin.sysRole.listFailed')" />
    <div v-else v-loading="listLoading" class="roles-layout">
      <nav class="role-list" :aria-label="$t('admin.sysRole.roleList')">
        <button
          v-for="role in roles"
          :key="role.roleId"
          type="button"
          class="role-card"
          :class="{ 'is-selected': selectedId === role.roleId }"
          :aria-pressed="selectedId === role.roleId"
          :disabled="roleActionBusy"
          @click="chooseRole(role)"
        >
          <span class="role-card__top">
            <i class="role-card__icon" :class="roleIcons[role.roleKey ?? ''] ?? 'ri-shield-user-line'" aria-hidden="true" />
            <span class="role-card__identity">
              <strong>{{ role.roleName }}</strong>
              <span class="role-card__tags">
                <el-tag size="small" type="info">{{ roleArea(role) }}</el-tag>
                <el-tag v-if="role.roleKey === 'admin'" size="small" type="warning">{{ $t('admin.sysRole.allPermissions') }}</el-tag>
              </span>
            </span>
            <i v-if="selectedId === role.roleId" class="role-card__check ri-checkbox-circle-fill" aria-hidden="true" />
          </span>
          <span class="role-card__description">{{ roleDescription(role) }}</span>
          <span v-if="typeof role.userCount === 'number' || role.pageCount !== undefined" class="role-card__count">
            <span v-if="typeof role.userCount === 'number'"><i class="ri-group-line" aria-hidden="true" />{{ $t('admin.sysRole.userCount', { count: role.userCount }) }}</span>
            <span v-if="role.pageCount !== undefined"><i class="ri-pages-line" aria-hidden="true" />{{ $t('admin.sysRole.grantedPageCount', { count: role.pageCount }) }}</span>
          </span>
        </button>
        <el-empty v-if="!listLoading && !roles.length" :description="$t('common.empty')" :image-size="70" />
      </nav>
      <section v-loading="detailLoading" class="permission-panel" :aria-label="$t('admin.sysRole.permissionPanel')">
        <el-alert v-if="detailError" type="error" :closable="false" :title="$t('admin.sysRole.detailFailed')">
          <el-button link type="primary" @click="retryDetail">{{ $t('admin.sysRole.retry') }}</el-button>
        </el-alert>
        <template v-else-if="selectedRole && !detailLoading">
          <header class="permission-panel__header">
            <div class="permission-panel__identity">
              <h3>{{ selectedRole.roleName }}</h3><el-tag size="small" type="info">{{ roleArea(selectedRole) }}</el-tag>
              <el-tag v-if="isAdmin" size="small" type="warning">{{ $t('admin.sysRole.allPermissions') }}</el-tag>
            </div>
            <span v-if="!isAdmin && dirty" class="unsaved-mark">{{ $t('admin.sysRole.unsaved') }}</span>
          </header>
          <div class="permission-panel__body">
            <el-alert v-if="isAdmin" :title="$t('admin.sysRole.adminReadonly')" type="info" show-icon :closable="false" />
            <el-form :ref="permissionForm.bindFormRef" :model="permissionForm.model" :rules="permissionForm.rules" class="permission-form" @submit.prevent>
              <el-form-item v-if="!isAdmin" :label="$t('admin.sysRole.dataScope')" prop="dataScope">
                <el-select v-model="permissionForm.model.dataScope" :disabled="!canEditRole || permissionForm.submitting">
                  <el-option v-for="option in dataScopeOptions" :key="option.value" :value="option.value" :label="option.label" />
                </el-select>
              </el-form-item>
              <PagePermissions
                :key="selectedRole.roleId"
                v-model="selectedPageIds"
                :groups="pageGroups"
                :readonly="!canEditRole"
                :disabled="permissionForm.submitting || confirming"
              />
              <div v-if="canEditRole" class="permission-actions">
                <span class="permission-hint">{{ $t('admin.sysRole.menuHint') }}</span>
                <el-button :disabled="!dirty || permissionForm.submitting || confirming" @click="resetChanges">{{ $t('admin.sysRole.discard') }}</el-button>
                <el-button type="primary" :loading="permissionForm.submitting" :disabled="!dirty || confirming" @click="savePermissions">{{ $t('admin.sysRole.save') }}</el-button>
              </div>
            </el-form>
          </div>
        </template>
        <el-empty v-else-if="!detailLoading" :description="$t('admin.sysRole.selectRole')" :image-size="80" />
      </section>
    </div>
    <el-dialog
      v-model="createRoleForm.visible"
      :title="$t('admin.sysRole.create')"
      width="min(440px, calc(100% - 32px))"
      :close-on-click-modal="false"
      :close-on-press-escape="!createRoleForm.submitting"
      :show-close="!createRoleForm.submitting"
    >
      <el-form
        :model="createRoleForm.model"
        label-position="top"
        @submit.prevent="submitCreateRole"
      >
        <el-form-item
          :label="$t('admin.sysRole.name')"
          required
          :error="roleNameTouched && invalidRoleName ? $t('admin.sysRole.nameRequired') : ''"
        >
          <el-input v-model="createRoleForm.model.roleName" :disabled="createRoleForm.submitting" />
        </el-form-item>
        <div class="create-role-actions">
          <el-button :disabled="createRoleForm.submitting" @click="createRoleForm.close">{{ $t('common.cancel') }}</el-button>
          <el-button type="primary" native-type="submit" :loading="createRoleForm.submitting">{{ $t('common.confirm') }}</el-button>
        </div>
      </el-form>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import PageContainer from '@/components/PageContainer/index.vue'
import { useForm } from '@/composables'
import { addRole, listRole, getRole, updateRole, roleMenuTreeselect, type RoleMenuNode } from '@/api/admin/sys-role'
import { useUserStore } from '@/stores/user'
import type { SysRole } from '@/types/admin'
import PagePermissions from './PagePermissions.vue'
import { grantedPages, pageCount, permissionGroups } from './permission-pages'

defineOptions({ name: 'SysRoleManage' })
const { t } = useI18n()
const user = useUserStore()
const canCreate = computed(() => user.roles.includes('admin'))
const canEdit = computed(() => user.permisaction.some(permission => permission === '*:*:*' || permission === 'admin:sysRole:edit'))
const roleOrder = ['admin', 'ops', 'nasub_portal', 'nasub_portal_sub']
const roleIcons: Record<string, string> = {
  admin: 'ri-shield-keyhole-line',
  ops: 'ri-settings-3-line',
  nasub_portal: 'ri-store-2-line',
  nasub_portal_sub: 'ri-user-shared-line'
}
interface RoleCard extends SysRole { pageCount?: number }
const roles = ref<RoleCard[]>([])
const listLoading = ref(false)
const listError = ref(false)
const detailLoading = ref(false)
const detailError = ref(false)
const selectedId = ref<number>()
const selectedRole = ref<SysRole>()
const selectedPageIds = ref<number[]>([])
const confirming = ref(false)
const isAdmin = computed(() => selectedRole.value?.roleKey === 'admin')
const isCustomRole = (role: SysRole | undefined) => role?.roleKey?.startsWith('nasub_custom_') ?? false
const canEditRole = computed(() => !isAdmin.value && canEdit.value && (!isCustomRole(selectedRole.value) || canCreate.value))
const menuOptions = ref<RoleMenuNode[]>([])
const pageGroups = computed(() => permissionGroups(menuOptions.value, selectedRole.value?.roleKey))
const saved = ref({ pageIds: [] as number[], dataScope: '' })
const sameIds = (left: number[], right: number[]) => {
  const a = [...left].sort((x, y) => x - y)
  const b = [...right].sort((x, y) => x - y)
  return a.length === b.length && a.every((id, i) => id === b[i])
}
const dirty = computed(() => !isAdmin.value && !!selectedRole.value && (
  permissionForm.model.dataScope !== saved.value.dataScope || !sameIds(selectedPageIds.value, saved.value.pageIds)
))
const permissionForm = useForm<SysRole>({
  defaultModel: () => ({ dataScope: '5' }),
  idKey: 'roleId',
  rules: computed(() => ({ dataScope: [{ required: true, message: t('admin.sysRole.dataScopePlaceholder'), trigger: 'change' }] })),
  submit: ({ roleId, roleKey, roleName, dataScope, status, remark }) => updateRole({
    roleId, roleKey, roleName, dataScope, status, remark, pageIds: [...selectedPageIds.value]
  }, roleId as number),
  successMessage: () => t('admin.sysRole.saved'),
  onSuccess: model => {
    saved.value = { dataScope: model.dataScope ?? '', pageIds: [...selectedPageIds.value] }
    const role = roles.value.find(item => item.roleId === model.roleId)
    if (role) role.pageCount = selectedPageIds.value.length
  }
})
let createdRoleId: number | undefined
const roleNameTouched = ref(false)
const createRoleForm = useForm({
  defaultModel: () => ({ roleName: '' }),
  async submit({ roleName }) {
    const response = await addRole({ roleName: roleName.trim() })
    createdRoleId = response.data
  },
  onSuccess: () => loadRoles(createdRoleId)
})
const invalidRoleName = computed(() => {
  const length = [...createRoleForm.model.roleName.trim()].length
  return length === 0 || length > 40
})
const roleActionBusy = computed(() =>
  listLoading.value || permissionForm.submitting || confirming.value || createRoleForm.visible || createRoleForm.submitting
)

const dataScopeOptions = computed(() => {
  const options = [
    { value: '1', label: t('admin.sysRole.dataScopes.all') },
    { value: '5', label: t('admin.sysRole.dataScopes.self') }
  ]
  const value = permissionForm.model.dataScope
  // Preserve legacy scopes until an operator explicitly changes them.
  if (value && !options.some(option => option.value === value)) options.push({ value, label: t('admin.sysRole.dataScopes.existing', { value }) })
  return options
})
const roleArea = (role: SysRole) => t(role.roleKey?.startsWith('nasub_portal') ? 'admin.sysRole.portal' : 'admin.sysRole.backend')
const roleDescription = (role: SysRole) => {
  const key = roleOrder.includes(role.roleKey ?? '') ? role.roleKey : 'other'
  return t(`admin.sysRole.descriptions.${key}`)
}
let detailToken = 0
let listToken = 0

async function confirmDiscard() {
  if (!dirty.value) return true
  confirming.value = true
  try {
    await ElMessageBox.confirm(t('admin.sysRole.discardConfirm'), t('common.notice'), {
      type: 'warning', confirmButtonText: t('admin.sysRole.discard'), cancelButtonText: t('common.cancel')
    })
    return true
  } catch { return false } finally { confirming.value = false }
}
async function loadDetail(role: SysRole) {
  const token = ++detailToken
  const roleId = role.roleId as number
  selectedId.value = roleId
  selectedRole.value = undefined
  menuOptions.value = []
  selectedPageIds.value = []
  permissionForm.reset()
  detailError.value = false
  detailLoading.value = true
  try {
    const [response, tree] = await Promise.all([
      getRole(roleId),
      roleMenuTreeselect(isCustomRole(role) ? roleId : 0)
    ])
    if (token !== detailToken) return
    if (!response.data?.roleId) throw new Error('Role detail is missing')
    const record = { ...response.data, menuIds: [...(response.data.menuIds ?? [])] }
    selectedRole.value = record
    Object.assign(permissionForm.model, record)
    menuOptions.value = tree.data?.menus ?? []
    selectedPageIds.value = grantedPages(pageGroups.value, record)
    const card = roles.value.find(item => item.roleId === roleId)
    if (card) card.pageCount = selectedPageIds.value.length
    saved.value = { dataScope: record.dataScope ?? '', pageIds: [...selectedPageIds.value] }
  } catch {
    if (token === detailToken) detailError.value = true
  } finally {
    if (token === detailToken) detailLoading.value = false
  }
}
async function chooseRole(role: SysRole) {
  if (selectedId.value === role.roleId || roleActionBusy.value) return
  if (await confirmDiscard()) await loadDetail(role)
}
async function openCreateRole() {
  if (!canCreate.value || roleActionBusy.value || !(await confirmDiscard())) return
  roleNameTouched.value = false
  createRoleForm.openCreate()
}
function submitCreateRole() {
  roleNameTouched.value = true
  if (canCreate.value && !invalidRoleName.value) void createRoleForm.submit()
}
async function refreshRoles() {
  if (roleActionBusy.value || !(await confirmDiscard())) return
  await loadRoles(selectedId.value)
}
async function loadRoles(preferredRoleId?: number) {
  const token = ++listToken
  ++detailToken
  listLoading.value = true
  listError.value = false
  selectedRole.value = undefined
  detailLoading.value = false
  detailError.value = false
  menuOptions.value = []
  try {
    const response = await listRole({ pageIndex: 1, pageSize: 1000 })
    if (token !== listToken) return
    roles.value = (response.data?.list ?? []).map(role => ({
      ...role,
      pageCount: pageCount(role)
    })).sort((a, b) => {
      const index = (role: SysRole) => { const i = roleOrder.indexOf(role.roleKey ?? ''); return i < 0 ? roleOrder.length : i }
      return index(a) - index(b)
    })
    const first = roles.value.find(role => role.roleId === preferredRoleId) ?? roles.value.find(role => role.roleKey === 'admin') ?? roles.value[0]
    if (first) await loadDetail(first)
  } catch {
    if (token === listToken) listError.value = true
  } finally { if (token === listToken) listLoading.value = false }
}
function retryDetail() {
  const role = roles.value.find(item => item.roleId === selectedId.value)
  if (role) void loadDetail(role)
}
function resetChanges() {
  permissionForm.model.dataScope = saved.value.dataScope
  selectedPageIds.value = [...saved.value.pageIds]
}
async function savePermissions() {
  if (!canEditRole.value || isAdmin.value || !dirty.value || detailLoading.value || detailError.value || permissionForm.submitting || confirming.value) return
  confirming.value = true
  try {
    await ElMessageBox.confirm(t('admin.sysRole.saveConfirm', { name: selectedRole.value?.roleName }), t('common.notice'), {
      type: 'warning', confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel')
    })
  } catch { return } finally { confirming.value = false }
  await permissionForm.submit()
}
onMounted(refreshRoles)
</script>

<style lang="scss" scoped>
.roles-header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px; margin-bottom: 24px; }
.roles-header-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin-inline-start: auto; }
.roles-header h2 { margin: 0 0 8px; font-size: 22px; color: var(--ga-text-1); }
.roles-header p { margin: 0; color: var(--ga-text-3); line-height: 1.6; }
.roles-header .el-button i { margin-right: 6px; }
.roles-layout { display: grid; grid-template-columns: clamp(260px, 27%, 410px) minmax(0, 1fr); gap: 18px; align-items: start; min-height: 480px; }
.role-list { display: grid; gap: 10px; min-width: 0; }
.role-card {
  display: grid;
  align-content: start;
  gap: 8px;
  min-width: 0;
  padding: 14px 16px;
  border: 1px solid var(--ga-border);
  border-radius: 10px;
  background: var(--ga-bg-container);
  color: var(--ga-text-1);
  font: inherit;
  text-align: start;
  cursor: pointer;
}
.role-card:hover { background: var(--ga-bg-subtle); border-color: color-mix(in srgb, var(--ga-brand) 35%, var(--ga-border)); }
.role-card.is-selected {
  border-color: color-mix(in srgb, var(--ga-brand) 60%, var(--ga-border));
  background: color-mix(in srgb, var(--ga-brand) 7%, var(--ga-bg-container));
}
.role-card:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 2px; }
.role-card:disabled { cursor: wait; }
.role-card__top { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: 8px; }
.role-card__icon { display: grid; place-items: center; width: 28px; height: 28px; border-radius: 7px; background: var(--ga-bg-subtle); color: var(--ga-text-2); font-size: 16px; }
.role-card.is-selected .role-card__top { color: color-mix(in srgb, var(--ga-brand) 65%, var(--ga-text-1)); }
.role-card.is-selected .role-card__icon { background: color-mix(in srgb, currentColor 12%, var(--ga-bg-container)); color: inherit; }
.role-card__check { font-size: 15px; }
.role-card__identity { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; min-width: 0; }
.role-card__identity strong { font-size: 15px; font-weight: 600; line-height: 1.45; overflow-wrap: anywhere; }
.role-card__tags { display: flex; flex-wrap: wrap; gap: 4px 6px; }
.role-card__description, .role-card__count { font-size: 12px; line-height: 1.6; color: var(--ga-text-2); }
.role-card__description { overflow-wrap: anywhere; }
.role-card__count { display: flex; flex-wrap: wrap; gap: 4px 14px; font-variant-numeric: tabular-nums; }
.role-card__count > span { display: inline-flex; align-items: center; gap: 4px; }
.permission-panel { min-height: 300px; overflow: hidden; border: 1px solid var(--ga-border-light); border-radius: 12px; }
.permission-panel__header { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 16px 20px; border-bottom: 1px solid var(--ga-border-light); }
.permission-panel__identity { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.permission-panel__identity h3 { margin: 0 4px 0 0; font-size: 16px; }
.permission-panel__body { padding: 20px; }
.permission-panel__body > .el-alert { margin-bottom: 16px; }
.permission-form .el-select { width: min(100%, 240px); }
.permission-hint { color: var(--ga-text-3); font-size: 12px; margin-right: auto; line-height: 1.6; }
.permission-actions { display: flex; align-items: center; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin-top: 18px; }
.create-role-actions { display: flex; justify-content: flex-end; gap: 8px; }
.roles-header-actions .el-button + .el-button,
.permission-actions .el-button + .el-button,
.create-role-actions .el-button + .el-button { margin-left: 0; }
.unsaved-mark { color: var(--el-color-warning); font-size: 12px; }
@media (max-width: 900px) { .roles-layout { grid-template-columns: minmax(200px, 30%) minmax(0, 1fr); gap: 12px; } .permission-panel__body { padding: 16px; } }
@media (max-width: 600px) {
  .permission-hint { width: 100%; }
  .roles-header { margin-bottom: 16px; align-items: flex-start; }
  .roles-header h2 { font-size: 20px; }
  .roles-layout { grid-template-columns: minmax(0, 1fr); }
  .role-list { grid-template-columns: repeat(auto-fit, minmax(min(190px, 100%), 1fr)); }
  .role-card { padding: 12px; }
  .permission-panel__header { padding: 16px; }
}
</style>
