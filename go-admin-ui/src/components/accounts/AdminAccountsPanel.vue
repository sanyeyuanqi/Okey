<template>
  <div class="admin-accounts-panel">
    <header v-if="standalone" class="administrator-header">
      <div>
        <h1>{{ $t('admin.accounts.admins') }}</h1>
        <p>{{ $t('admin.accounts.adminPageHint') }}</p>
      </div>
    </header>
    <el-row :gutter="16">
      <el-col :span="24" :xs="24">
        <ProTable :table="table" :panels="false" :selection="!standalone" row-key="userId" :actions-width="140">
          <template #search>
            <el-form-item :label="$t('admin.sysUser.username')">
              <el-input
                v-model="table.query.username"
                :placeholder="$t('admin.sysUser.usernamePlaceholder')"
                clearable
              />
            </el-form-item>
            <el-form-item :label="$t('admin.sysUser.status')">
              <el-select
                v-model="table.query.status"
                :placeholder="$t('admin.sysUser.statusPlaceholder')"
                clearable
              >
                <el-option
                  v-for="item in sys_normal_disable"
                  :key="item.value"
                  :label="item.label"
                  :value="item.value"
                />
              </el-select>
            </el-form-item>
          </template>

          <template #toolbar>
            <el-button
              v-permisaction="['admin:sysUser:add']"
              type="primary"
              :loading="standalone && rolesLoading"
              @click="handleAdd"
            >{{ $t(standalone ? 'admin.accounts.createAdmin' : 'common.add') }}</el-button>
            <!-- Plain, not filled: these act on a selection and are usually
                 disabled, and a disabled filled button reads as broken rather
                 than as "pick a row first". See AGENTS.md. -->
            <el-button
              v-if="!standalone"
              v-permisaction="['admin:sysUser:edit']"
              :disabled="table.single"
              @click="handleEditSelected"
            >{{ $t('common.edit') }}</el-button>
            <el-button
              v-if="!standalone"
              v-permisaction="['admin:sysUser:remove']"
              type="danger"
              plain
              :disabled="table.multiple || table.selectedIds.some(id => Number(id) === 1)"
              @click="remove(table.selectedIds)"
            >{{ $t('common.delete') }}</el-button>
          </template>

          <!-- min-width, not width: width is rigid and overflows the container,
               min-width lets el-table fit and redistribute. See AGENTS.md. -->
          <el-table-column :label="$t('admin.sysUser.userId')" prop="userId" min-width="70" sortable="custom" />
          <el-table-column
            :label="$t('admin.sysUser.loginName')"
            prop="username"
            min-width="100"
            sortable="custom"
            show-overflow-tooltip
          />
          <el-table-column
            :label="$t('admin.sysUser.nickNameColumn')"
            prop="nickName"
            min-width="85"
            show-overflow-tooltip
          />
          <el-table-column
            :label="$t('admin.sysUser.roleColumn')"
            prop="roleId"
            min-width="90"
            show-overflow-tooltip
          >
            <template #default="{ row }">{{ roleNameOf(row.roleId) }}</template>
          </el-table-column>
          <el-table-column :label="$t('admin.sysUser.status')" prop="status" width="96" sortable="custom">
            <template #default="{ row }">
              <el-switch
                v-model="row.status"
                :disabled="row.userId === 1 || !canEdit"
                active-value="2"
                inactive-value="1"
                @change="handleStatusChange(row)"
              />
            </template>
          </el-table-column>
          <el-table-column :label="$t('common.createdAt')" prop="createdAt" min-width="110" sortable="custom">
            <template #default="{ row }"><DateCell :value="row.createdAt" /></template>
          </el-table-column>
          <template #actions="{ row }">
            <el-button
              v-permisaction="['admin:sysUser:edit']"
              link
              type="primary"
              @click="handleEdit(row)"
            >{{ $t('common.edit') }}</el-button>
            <el-button
              v-if="row.userId !== 1"
              v-permisaction="['admin:sysUser:remove']"
              link
              type="danger"
              @click="remove(row.userId)"
            >{{ $t('common.delete') }}</el-button>
            <!-- Icon rather than the words: this column is pinned, so its width
                 comes out of the columns that scroll past it. -->
            <el-button
              v-permisaction="['admin:sysUser:resetPassword']"
              link
              type="primary"
              class="row-icon-action"
              :title="$t('admin.sysUser.resetPasswordFor', { name: row.username })"
              @click="handleResetPwd(row)"
            >
              <el-icon><Key /></el-icon>
            </el-button>
          </template>
        </ProTable>
      </el-col>
    </el-row>

    <!-- Create / edit -->
    <el-dialog
      v-model="userForm.visible"
      :title="userForm.title"
      width="640px"
      :close-on-click-modal="false"
      @closed="userForm.reset"
    >
      <el-form
        :ref="userForm.bindFormRef"
        v-loading="userForm.loading"
        :model="userForm.model"
        :rules="userForm.rules"
        label-width="auto"
      >
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item :label="$t('admin.sysUser.nickName')" prop="nickName">
              <el-input
                v-model="userForm.model.nickName"
                :placeholder="$t('admin.sysUser.nickNamePlaceholder')"
              />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="$t('admin.sysUser.username')" prop="username">
              <el-input
                v-model="userForm.model.username"
                :placeholder="$t('admin.sysUser.usernamePlaceholder')"
              />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="$t('admin.sysUser.status')" prop="status">
              <el-radio-group v-model="userForm.model.status" :disabled="userForm.model.userId === 1">
                <el-radio
                  v-for="item in sys_normal_disable"
                  :key="item.value"
                  :value="item.value"
                >{{ item.label }}</el-radio>
              </el-radio-group>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="$t('admin.sysUser.role')" prop="roleId">
              <el-select
                v-model="userForm.model.roleId"
                :disabled="userForm.model.userId === 1"
                :loading="rolesLoading"
                :placeholder="$t('common.selectPlaceholder')"
                style="width: 100%"
              >
                <el-option
                  v-for="item in roleOptions"
                  :key="item.roleId"
                  :label="item.roleName"
                  :value="item.roleId"
                  :disabled="item.status === '1'"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="24">
            <el-form-item :label="$t('admin.sysUser.remark')" prop="remark">
              <el-input
                v-model="userForm.model.remark"
                type="textarea"
                :placeholder="$t('admin.sysUser.remarkPlaceholder')"
              />
            </el-form-item>
          </el-col>
        </el-row>
        <el-alert
          v-if="!userForm.isEdit"
          :title="$t('common.initialPasswordHint', { password: DEFAULT_ACCOUNT_PASSWORD })"
          type="info"
          :closable="false"
          show-icon
        />
      </el-form>
      <template #footer>
        <el-button @click="userForm.close">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="userForm.submitting" @click="userForm.submit">
          {{ $t('common.dialogConfirm') }}
        </el-button>
      </template>
    </el-dialog>

    <!-- Password reset: a second form on the same page, with its own model,
         its own validation and its own in-flight state -->
    <el-dialog
      v-model="passwordForm.visible"
      :title="$t('admin.sysUser.resetPassword')"
      width="420px"
      :close-on-click-modal="false"
      @closed="passwordForm.reset"
    >
      <el-form
        :ref="passwordForm.bindFormRef"
        :model="passwordForm.model"
        :rules="passwordForm.rules"
        label-width="auto"
      >
        <el-form-item :label="$t('admin.sysUser.user')">
          <span>{{ passwordForm.model.username }}</span>
        </el-form-item>
        <el-form-item :label="$t('admin.sysUser.newPassword')" prop="password">
          <el-input
            v-model="passwordForm.model.password"
            type="password"
            :placeholder="$t('admin.sysUser.newPasswordPlaceholder')"
            show-password
            @keyup.enter="passwordForm.submit"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="passwordForm.close">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="passwordForm.submitting" @click="passwordForm.submit">
          {{ $t('common.dialogConfirm') }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onActivated, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessageBox } from 'element-plus'
import { Key } from '@element-plus/icons-vue'
import type { FormRules } from 'element-plus'

import ProTable from '@/components/ProTable/index.vue'
import DateCell from '@/components/DateCell/index.vue'
import { STATUS_NORMAL } from '@/api/status'
import { useTable, useForm, useDict, useRemove } from '@/composables'
import { msgSuccess } from '@/utils/message'
import { useUserStore } from '@/stores/user'
import { DEFAULT_ACCOUNT_PASSWORD } from '@/constants/accounts'

import {
  listUser, listAdministrators, getUser, addUser, updateUser, delUser, resetUserPwd, changeUserStatus
} from '@/api/admin/sys-user'
import { listRole } from '@/api/admin/sys-role'

import type { SysRole, SysUser, SysUserQuery } from '@/types/admin'

// Must match the menu_name the backend serves, or keep-alive silently misses
defineOptions({ name: 'AdminAccountsPanel' })

const props = withDefaults(defineProps<{ standalone?: boolean }>(), { standalone: false })
const { t } = useI18n()
const user = useUserStore()
const canEdit = computed(() => user.permisaction.some(p => ['*:*:*', 'admin:sysUser:edit'].includes(p)))

// ── The list ──────────────────────────────────────────────────────
const table = useTable<SysUser, SysUserQuery>({
  api: query => props.standalone ? listAdministrators(query) : listUser({ ...query, accountType: 'admin' }),
  idKey: 'userId',
  defaultQuery: () => ({
    username: undefined,
    status: undefined
  })
})

const { sys_normal_disable } = useDict('sys_normal_disable')

// ── Options for the form ──────────────────────────────────────────
const roleOptions = ref<SysRole[]>([])
const rolesLoading = ref(false)
const CUSTOM_ACCOUNT_ROLE_PREFIX = 'nasub_custom_'
const isAccountRole = (role: SysRole) =>
  ['admin', 'ops'].includes(role.roleKey ?? '') ||
  (!!role.roleKey?.startsWith(CUSTOM_ACCOUNT_ROLE_PREFIX) && role.roleKey.length > CUSTOM_ACCOUNT_ROLE_PREFIX.length)
let roleRequest: Promise<boolean> | undefined

// The list endpoint returns only roleId, and the form already loads every
// assignable role -- mapping through that list costs nothing extra, and a
// deleted role or a user without one degrades to '-' instead of a number.
const roleNameOf = (roleId?: number) =>
  roleOptions.value.find(role => role.roleId === roleId)?.roleName ?? '-'

function loadRoleOptions(): Promise<boolean> {
  if (roleRequest) return roleRequest
  rolesLoading.value = true
  roleRequest = (async() => {
    try {
      const roles = await listRole({ pageSize: 1000 })
      roleOptions.value = (roles.data?.list ?? []).filter(isAccountRole)
      return true
    } catch {
      // Never offer stale permissions after a failed refresh. The interceptor
      // has already explained the lookup failure.
      roleOptions.value = []
      return false
    } finally {
      rolesLoading.value = false
      roleRequest = undefined
    }
  })()
  return roleRequest
}

// A cached account screen must see roles created while it was inactive.
// The shared in-flight promise deduplicates initial mount + activation.
onMounted(() => { void loadRoleOptions() })
onActivated(() => { void loadRoleOptions() })

// ── Create / edit ─────────────────────────────────────────────────
/**
 * Rebuilt whenever the language changes.
 *
 * A plain object here is evaluated once, when the page is set up, and the page
 * is kept alive -- so a message already rendered under a field, 用户名称不能为空,
 * would keep that language after the reader switched. useForm unwraps the ref,
 * so :rules="userForm.rules" is unchanged.
 */
const userRules = computed<FormRules>(() => ({
  username: [{ required: true, message: t('admin.sysUser.rules.username'), trigger: 'blur' }],
  nickName: [{ required: true, message: t('admin.sysUser.rules.nickName'), trigger: 'blur' }],
  roleId: [{ required: true, message: t('admin.accounts.roleRequired'), trigger: 'change' }],
  email: [],
  phone: []
}))

const userForm = useForm<SysUser, number>({
  defaultModel: () => ({
    userId: undefined,
    username: undefined,
    nickName: undefined,
    status: STATUS_NORMAL,
    remark: undefined,
    roleId: undefined
  }),
  idKey: 'userId',
  rules: userRules,
  api: { get: getUser, add: addUser, update: updateUser },
  // Computed, not `t(...)` directly: useForm reads the option on every render,
  // so a string resolved here once would pin the dialog to the language the
  // page was opened in.
  title: {
    create: computed(() => t(props.standalone ? 'admin.accounts.createAdmin' : 'admin.sysUser.addTitle')),
    edit: computed(() => t(props.standalone ? 'admin.accounts.editAdmin' : 'admin.sysUser.editTitle'))
  },
  onSuccess: () => table.getList()
})

const handleAdd = async() => {
  if (!(await loadRoleOptions())) return
  userForm.openCreate({
    roleId: roleOptions.value.find(role => role.roleKey === 'ops' && role.status !== '1')?.roleId
  })
}

const handleEdit = async(row: SysUser) => {
  if (!(await loadRoleOptions())) return
  await userForm.openEdit(row)
}

// Hands over the selected row rather than its id: openEdit reads the key off it
// either way, and the row is already typed as a SysUser.
const handleEditSelected = () => handleEdit(table.selection[0])

// ── Password reset ────────────────────────────────────────────────
interface PasswordModel {
  userId?: number
  username?: string
  password: string
}

/** Computed for the same reason userRules is. */
const passwordRules = computed<FormRules>(() => ({
  password: [
    { required: true, message: t('admin.sysUser.rules.newPassword'), trigger: 'blur' },
    { min: 6, max: 20, message: t('admin.sysUser.rules.passwordLength'), trigger: 'blur' }
  ]
}))

const passwordForm = useForm<PasswordModel>({
  defaultModel: () => ({ userId: undefined, username: undefined, password: '' }),
  rules: passwordRules,
  // Not a create/update pair, so it supplies its own handler. The old page used
  // ElMessageBox.prompt, which cannot validate a length or mask the input.
  submit: model => resetUserPwd(model.userId as number, model.password),
  // A function rather than a string: useForm keeps whatever it is given, and a
  // string would be resolved once, at setup.
  successMessage: () => t('admin.sysUser.resetOk')
})

const handleResetPwd = (row: SysUser) => {
  passwordForm.openCreate({ userId: row.userId, username: row.username })
}

// ── Row actions ───────────────────────────────────────────────────
const { remove } = useRemove({
  api: delUser,
  // The count is both a named value and the plural choice: Chinese needs one
  // form, English needs two, and passing it twice lets each pack decide.
  confirmText: count => t('admin.sysUser.removeConfirm', { count }, count),
  onSuccess: () => table.getList()
})

const handleStatusChange = async(row: SysUser) => {
  const enabling = row.status === '2'
  const revert = () => { row.status = enabling ? '1' : '2' }

  // Two whole sentences rather than a verb spliced into one: 启用/停用 is the
  // object of the Chinese sentence but the verb of the English one.
  const question = enabling
    ? t('admin.sysUser.enableConfirm', { name: row.username })
    : t('admin.sysUser.disableConfirm', { name: row.username })

  try {
    await ElMessageBox.confirm(question, t('common.notice'), {
      type: 'warning',
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('common.cancel')
    })
  } catch {
    revert()
    return
  }

  try {
    await changeUserStatus(row)
    msgSuccess(enabling ? t('admin.sysUser.enableOk') : t('admin.sysUser.disableOk'))
  } catch {
    // The switch has already moved; put it back so it matches the server
    revert()
  }
}
</script>

<style lang="scss" scoped>
.administrator-header {
  margin-bottom: 24px;

  h1 {
    margin: 0;
    color: var(--ga-text-1);
    font-size: 22px;
    font-weight: 650;
    line-height: 32px;
  }

  p {
    margin: 6px 0 0;
    color: var(--ga-text-3);
    font-size: 13px;
    line-height: 22px;
  }

}
</style>
