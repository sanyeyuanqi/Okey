<template>
  <PageContainer card class="sub-accounts-page">
    <header class="sub-accounts-header">
      <h1>{{ $t('nasub.adminSubs.title') }}</h1>
      <div class="sub-accounts-header__actions">
        <el-button v-permisaction="['nasub:adminSubs:add']" type="primary" @click="openCreate">
          <i class="ri-add-line" aria-hidden="true" />
          {{ $t('nasub.adminSubs.createTitle') }}
        </el-button>
        <el-button :loading="table.loading" @click="table.getList()">
          <i class="ri-refresh-line" aria-hidden="true" />
          {{ $t('common.refresh') }}
        </el-button>
      </div>
    </header>

    <el-alert class="sub-accounts-description" type="info" :closable="false" show-icon>
      {{ $t('nasub.adminSubs.description') }}
    </el-alert>

    <ProTable :table="table" :panels="false" row-key="userId" :actions-width="160">
      <el-table-column :label="$t('nasub.adminSubs.id')" prop="userId" min-width="80" />
      <el-table-column :label="$t('nasub.users.username')" prop="username" min-width="150" show-overflow-tooltip />
      <el-table-column :label="$t('nasub.users.name')" prop="nickName" min-width="150" show-overflow-tooltip />
      <el-table-column :label="$t('nasub.adminSubs.parent')" prop="parentId" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">{{ parentLabel(row) }}</template>
      </el-table-column>
      <el-table-column :label="$t('nasub.adminSubs.channelCount')" prop="channels" min-width="120" />
      <el-table-column :label="$t('nasub.adminSubs.usage')" prop="usedUsd" min-width="150">
        <template #default="{ row }"><span class="sub-accounts-amount">{{ formatUsage(row.usedUsd) }}</span></template>
      </el-table-column>
      <el-table-column :label="$t('admin.sysUser.status')" prop="status" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === '2' ? 'success' : 'info'" size="small" disable-transitions>
            {{ $t(row.status === '2' ? 'nasub.channels.enabled' : 'nasub.channels.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <template #actions="{ row }">
        <el-button v-permisaction="['nasub:adminSubs:edit']" link type="primary" @click="openEdit(row)">
          {{ $t('common.edit') }}
        </el-button>
      </template>
    </ProTable>

    <el-dialog
      v-model="createForm.visible"
      :title="$t('nasub.adminSubs.createTitle')"
      width="480px"
      append-to-body
      :close-on-click-modal="false"
      @closed="createForm.reset"
    >
      <el-form :ref="createForm.bindFormRef" :model="createForm.model" :rules="createRules" label-position="top">
        <el-form-item :label="$t('nasub.adminSubs.parent')" prop="parentId">
          <el-select
            v-model="createForm.model.parentId"
            filterable
            remote
            :remote-method="searchParents"
            :loading="parentsLoading"
            :placeholder="$t('nasub.adminSubs.parentPlaceholder')"
            :no-data-text="$t('nasub.adminSubs.noSuppliers')"
          >
            <el-option
              v-for="parent in parents"
              :key="parent.userId"
              :value="parent.userId"
              :label="`${parent.username} · ${parent.nickName}`"
              :disabled="parent.status !== '2'"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="$t('nasub.users.username')" prop="username">
          <el-input v-model="createForm.model.username" maxlength="64" autocomplete="off" />
        </el-form-item>
        <el-form-item :label="$t('nasub.users.name')" prop="nickName">
          <el-input v-model="createForm.model.nickName" maxlength="128" />
        </el-form-item>
        <el-alert type="info" :closable="false" show-icon>
          {{ $t('common.initialPasswordHint', { password: DEFAULT_ACCOUNT_PASSWORD }) }}
        </el-alert>
      </el-form>
      <template #footer>
        <el-button @click="createForm.close">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="createForm.submitting" @click="createForm.submit">
          {{ $t('common.dialogConfirm') }}
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="editForm.visible"
      :title="$t('nasub.adminSubs.editTitle')"
      width="480px"
      append-to-body
      :close-on-click-modal="false"
      @closed="editForm.reset"
    >
      <el-form :ref="editForm.bindFormRef" :model="editForm.model" :rules="editRules" label-position="top">
        <el-form-item :label="$t('nasub.adminSubs.parent')">
          <el-input :model-value="editForm.model.parent" disabled />
        </el-form-item>
        <el-form-item :label="$t('nasub.users.username')">
          <el-input :model-value="editForm.model.username" disabled />
        </el-form-item>
        <el-form-item :label="$t('nasub.users.name')" prop="nickName">
          <el-input v-model="editForm.model.nickName" maxlength="128" />
        </el-form-item>
        <el-form-item :label="$t('admin.sysUser.status')" prop="status">
          <el-radio-group v-model="editForm.model.status">
            <el-radio value="2">{{ $t('nasub.channels.enabled') }}</el-radio>
            <el-radio value="1">{{ $t('nasub.channels.disabled') }}</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="$t('nasub.users.newPwd')" prop="password">
          <el-input v-model="editForm.model.password" type="password" show-password :placeholder="$t('nasub.users.newPwdHint')" maxlength="128" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editForm.close">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="editForm.submitting" @click="editForm.submit">
          {{ $t('common.dialogConfirm') }}
        </el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { FormRules } from 'element-plus'
import PageContainer from '@/components/PageContainer/index.vue'
import ProTable from '@/components/ProTable/index.vue'
import { useTable, useForm } from '@/composables'
import { DEFAULT_ACCOUNT_PASSWORD } from '@/constants/accounts'
import { listSuppliers, type SupplierView } from '@/api/nasub'
import { listAdminSubAccounts, createAdminSubAccount, updateAdminSubAccount, type AdminSubAccount } from '@/api/nasub/admin-subs'

defineOptions({ name: 'NaSubAdminSubAccounts' })

interface CreateModel { parentId?: number; username: string; nickName: string }
interface EditModel { userId: number; username: string; nickName: string; password: string; parent: string; status: string }

const { t } = useI18n()
const table = useTable<AdminSubAccount>({
  api: listAdminSubAccounts,
  idKey: 'userId'
})
const parentLabel = (row: AdminSubAccount) => row.parentUsername
  ? `${row.parentUsername}${row.parentNickName ? ` · ${row.parentNickName}` : ''}`
  : `#${row.parentId}`
const formatUsage = (value: number | null) => typeof value === 'number' && Number.isFinite(value) ? `$${value.toFixed(4)}` : '—'

const parents = ref<SupplierView[]>([])
const parentsLoading = ref(false)
let parentRequest = 0
async function searchParents(username = '') {
  const request = ++parentRequest
  parentsLoading.value = true
  try {
    const response = await listSuppliers({ level: 2, username: username.trim() || undefined, pageIndex: 1, pageSize: 20 })
    if (request === parentRequest) parents.value = response.data?.list ?? []
  } catch {
    if (request === parentRequest) parents.value = []
    // Errors are already reported by the request interceptor.
  } finally {
    if (request === parentRequest) parentsLoading.value = false
  }
}

const createRules = computed<FormRules>(() => ({
  parentId: [{ required: true, message: t('nasub.adminSubs.parentRequired'), trigger: 'change' }],
  username: [
    { required: true, whitespace: true, message: t('admin.sysUser.rules.username'), trigger: 'blur' },
    { min: 3, max: 64, message: t('nasub.adminSubs.usernameLength'), trigger: 'blur' }
  ],
  nickName: [{ required: true, whitespace: true, message: t('admin.sysUser.rules.nickName'), trigger: 'blur' }]
}))
const createForm = useForm<CreateModel>({
  defaultModel: () => ({ parentId: undefined, username: '', nickName: '' }),
  rules: createRules,
  submit: model => {
    return createAdminSubAccount({ username: model.username.trim(), nickName: model.nickName.trim(), parentId: model.parentId as number })
  },
  onSuccess: () => table.getList()
})
function openCreate() {
  createForm.openCreate()
  parents.value = []
  void searchParents()
}

const editRules = computed<FormRules>(() => ({
  nickName: [{ required: true, whitespace: true, message: t('admin.sysUser.rules.nickName'), trigger: 'blur' }],
  password: [{ min: 6, max: 128, message: t('nasub.adminSubs.passwordLength'), trigger: 'blur' }],
  status: [{ required: true, trigger: 'change' }]
}))
const editForm = useForm<EditModel>({
  defaultModel: () => ({ userId: 0, username: '', nickName: '', password: '', parent: '', status: '2' }),
  rules: editRules,
  submit: model => updateAdminSubAccount(model.userId, { nickName: model.nickName.trim(), password: model.password || undefined, status: model.status }),
  successMessage: () => t('common.editSuccess'),
  onSuccess: () => table.getList()
})
function openEdit(row: AdminSubAccount) {
  editForm.openCreate({ userId: row.userId, username: row.username, nickName: row.nickName, password: '', parent: parentLabel(row), status: row.status })
}
</script>

<style scoped lang="scss">
.sub-accounts-page {
  :deep(.page-container__body) { min-height: calc(100vh - 130px); border-radius: 16px; }
  :deep(.el-card__body) { padding: 26px; }
  :deep(.el-table) { --el-table-header-bg-color: var(--ga-bg-subtle); }
  :deep(.el-table__header th) { height: 54px; color: var(--ga-text-2); font-weight: 600; }
  :deep(.el-table__row td) { height: 58px; }
  :deep(.el-select) { width: 100%; }
}
.sub-accounts-header {
  display: flex;
  gap: 20px;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;

  h1 { margin: 0; color: var(--ga-text-1); font-size: 22px; font-weight: 650; line-height: 32px; }
  &__actions { display: flex; gap: 8px; flex-shrink: 0; }
  .el-button { margin: 0; border-radius: 8px; }
  i { margin-right: 6px; font-size: 16px; }
}
.sub-accounts-description {
  min-height: 74px;
  margin-bottom: 18px;
  padding: 16px 20px;
  border: 1px solid var(--el-color-primary-light-7);
  border-radius: 12px;
  background: var(--el-color-primary-light-9);

  :deep(.el-alert__icon) { color: var(--el-color-primary); }
  :deep(.el-alert__content) { color: var(--ga-text-2); font-size: 13px; line-height: 22px; }
}
.sub-accounts-amount { font-variant-numeric: tabular-nums; }
@media (max-width: 767px) {
  .sub-accounts-page :deep(.el-card__body) { padding: 16px 12px; }
  .sub-accounts-header { flex-direction: column; align-items: flex-start; gap: 12px; }
  .sub-accounts-description { padding: 12px; }
}
</style>
