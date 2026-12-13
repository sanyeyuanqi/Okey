<template>
  <PageContainer>
    <el-card shadow="never" class="pool-list">
      <div class="pool-list__header">
        <h2>{{ t('nasub.pools.upstreamSites') }} <small>{{ table.total }}</small></h2>
        <div class="pool-list__tools">
          <el-button :aria-expanded="filtersVisible" @click="filtersVisible = !filtersVisible">
            {{ t('nasub.pools.filter') }}
          </el-button>
          <el-button :loading="table.loading" @click="table.getList">{{ t('common.refresh') }}</el-button>
          <el-button v-permisaction="['nasub:pools:add']" type="primary" @click="openCreate">
            {{ t('nasub.pools.addTitle') }}
          </el-button>
        </div>
      </div>
      <el-form v-show="filtersVisible" inline class="pool-list__filters" @submit.prevent="table.search()">
        <el-form-item :label="t('nasub.pools.name')"><el-input v-model="table.query.name" clearable /></el-form-item>
        <el-form-item :label="t('nasub.pools.uploadSwitch')">
          <el-select v-model="table.query.all">
            <el-option :label="t('nasub.pools.allPools')" value="all" />
            <el-option :label="t('nasub.pools.enabledOnly')" value="enabled" />
            <el-option :label="t('nasub.pools.disabledOnly')" value="disabled" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="table.resetQuery">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      <ProTable :table="table" row-key="id" :panels="false" :actions-width="150" actions-align="center">
        <el-table-column label="ID" prop="id" min-width="60" />
        <el-table-column :label="t('nasub.pools.site')" prop="name" min-width="100" align="center" card-role="title">
          <template #default="{ row }">
            <div class="pool-list__site">
              <el-button link type="primary" class="pool-list__name" @click="openRules(row)">{{ row.name }}</el-button>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('nasub.pools.addressAndAuth')" prop="base_url" min-width="160" align="center">
          <template #default="{ row }">
            <div class="pool-list__connection">
              <div class="pool-list__address" :title="row.base_url">{{ row.base_url }}</div>
              <div class="pool-list__meta">
                <span>{{ t(authLabels[poolAuthMode(row)]) }}</span>
                <el-tag v-if="!row.pat_set" size="small" type="danger">{{ t('nasub.pools.noCredentials') }}</el-tag>
                <el-tooltip v-if="row.reason" :content="row.reason" placement="top">
                  <el-tag size="small" type="warning">{{ t('nasub.pools.unavailable') }}</el-tag>
                </el-tooltip>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('nasub.pools.receiving')" min-width="280">
          <template #default="{ row }">
            <el-tag v-if="row.intake_configured === false" type="warning" size="small">{{ t('nasub.pools.awaitingSetup') }}</el-tag>
            <el-tag v-else-if="row.accepted_categories?.length === 0" type="info" size="small">{{ t('nasub.pools.receiveNone') }}</el-tag>
            <div v-else class="pool-list__tags">
              <el-tag v-if="row.accepted_categories == null" type="success" size="small">
                {{ t('nasub.pools.allCategories', { count: row.category_options?.length ?? 0 }) }}
              </el-tag>
              <el-tag v-for="category in receivingCategories(row)" :key="category.code" size="small">{{ category.name }}</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('nasub.pools.uploadSwitch')" min-width="88" align="center">
          <template #default="{ row }">
            <el-tooltip :content="t('nasub.pools.uploadHint')" placement="top">
              <el-switch
                :model-value="row.accept_new"
                :aria-label="t('nasub.pools.uploadSwitch') + ' · ' + row.name"
                :disabled="!canEdit || toggling !== null"
                :loading="toggling === row.id"
                @change="toggleAccept(row, $event as boolean)"
              />
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column :label="t('nasub.pools.lastChange')" min-width="116" align="center">
          <template #default="{ row }">
            <template v-if="row.intake_updated_at">
              <DateCell :value="row.intake_updated_at" pattern="{y}-{m}-{d} {h}:{i}" />
              <div v-if="row.intake_updated_by" class="pool-list__actor">{{ row.intake_updated_by }}</div>
            </template>
            <span v-else>—</span>
          </template>
        </el-table-column>
        <template #actions="{ row }">
          <div class="pool-list__actions">
            <el-button size="small" :loading="openingRules === row.id" @click="openRules(row)">{{ t('nasub.pools.pushRules') }}</el-button>
            <el-dropdown v-if="canEdit || canDelete" trigger="click">
              <el-button link :aria-label="t('nasub.pools.moreActions')" :title="t('nasub.pools.moreActions')">
                <el-icon class="pool-list__more-icon"><MoreFilled /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item v-if="canEdit" @click="openEdit(row)">{{ t('common.edit') }}</el-dropdown-item>
                  <el-dropdown-item v-if="canDelete" :divided="canEdit" :disabled="removing" @click="removeSite(row)">
                    <span class="pool-list__delete">{{ t('common.delete') }}</span>
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </ProTable>
    </el-card>
    <PoolPushRules
      v-if="rulesPool"
      :key="rulesPool.id"
      :pool="rulesPool"
      :editable="canEdit"
      @close="rulesPool = null"
      @saved="table.getList"
    />

    <!-- 表单（新建/修改）：Escape 不直接关窗，
         填到一半误触不丢内容 -->
    <el-dialog
      v-model="form.visible"
      :title="form.id ? $t('nasub.pools.editTitle') : $t('nasub.pools.addTitle')"
      top="6vh"
      append-to-body
      :close-on-click-modal="false"
      :close-on-press-escape="false"
      class="ga-dlg pool-credentials-dialog"
      @closed="clearClosedCredentials"
    >
      <el-form ref="formRef" :model="form.model" :rules="rules" label-position="top">
        <el-form-item :label="$t('nasub.pools.dialect')" required>
          <el-select v-model="form.model.authMode" :aria-label="$t('nasub.pools.dialect')" @change="changeAuthMode">
            <el-option value="login" :label="$t(authLabels.login)" />
            <el-option value="bearer" :label="$t(authLabels.bearer)" />
            <el-option v-if="form.saved && poolAuthMode(form.saved) === 'legacy_token'" value="legacy_token" :label="$t(authLabels.legacy_token)" />
          </el-select>
        </el-form-item>
        <el-form-item :label="$t('nasub.pools.name')" prop="name">
          <!-- show-word-limit 把 40 上限写在框上；触发器加 change 让红字
               随输入即时消长（见 rules 注释） -->
          <el-input v-model="form.model.name" maxlength="40" show-word-limit />
        </el-form-item>
        <el-form-item :label="$t('nasub.pools.baseUrl')" prop="base_url">
          <el-input v-model="form.model.base_url" placeholder="http://newapi:3000" />
          <!-- 改地址改为保存时弹确认（原底部复选框易被忽略），见 save() -->
        </el-form-item>
        <template v-if="form.model.authMode === 'login'">
          <el-form-item :label="$t('nasub.pools.loginUser')" prop="patUser">
            <el-input v-model="form.model.patUser" autocomplete="off" :placeholder="secretPlaceholder" />
          </el-form-item>
          <el-form-item :label="$t('nasub.pools.loginPass')" prop="patPass">
            <el-input v-model="form.model.patPass" type="password" show-password autocomplete="new-password" :placeholder="secretPlaceholder" />
          </el-form-item>
        </template>
        <template v-else-if="form.model.authMode === 'bearer'">
          <el-form-item :label="$t('nasub.pools.accessToken')" prop="token">
            <el-input v-model="form.model.token" type="password" show-password autocomplete="new-password" :placeholder="secretPlaceholder || $t('nasub.pools.tokenPlaceholder')" />
          </el-form-item>
          <el-form-item :label="$t('nasub.pools.newApiUser')" prop="newApiUser">
            <el-input-number v-model="form.model.newApiUser" :controls="false" :aria-label="$t('nasub.pools.newApiUser')" />
          </el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="form.visible = false">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ $t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { computed, nextTick, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox, type FormInstance, type FormRules } from 'element-plus'

import { MoreFilled } from '@element-plus/icons-vue'
import DateCell from '@/components/DateCell/index.vue'
import PoolPushRules from './PoolPushRules.vue'
import { useUserStore } from '@/stores/user'
import PageContainer from '@/components/PageContainer/index.vue'
import ProTable from '@/components/ProTable/index.vue'
import { useRemove, useTable } from '@/composables'
import {
  listPools, getPool, addPool, updatePool, deletePool,
  type PoolView, type PoolControl, type PoolAuthMode
} from '@/api/nasub'

// Must match the menu_name the backend serves, or keep-alive silently misses
defineOptions({ name: 'NaSubPools' })

const { t } = useI18n()

const saving = ref(false)

const filtersVisible = ref(false)
const user = useUserStore()
const canEdit = computed(() => user.permisaction.some(p => p === '*:*:*' || p === 'nasub:pools:edit'))
const canDelete = computed(() => user.permisaction.some(p => p === '*:*:*' || p === 'nasub:pools:delete'))
const rulesPool = ref<PoolView | null>(null)
const openingRules = ref<number>()

async function openRules(row: PoolView) {
  if (openingRules.value != null) return
  openingRules.value = row.id
  try {
    // Only the detail response includes the selectable models for each category.
    rulesPool.value = canEdit.value ? (await getPool(row.id)).data : row
  } finally {
    openingRules.value = undefined
  }
}

const table = useTable<PoolView, { name?: string; all?: string }>({
  api: listPools,
  idKey: 'id',
  defaultQuery: () => ({ name: undefined, all: 'all' })
})

function receivingCategories(pool: PoolView) {
  const options = pool.category_options ?? []
  if (pool.accepted_categories == null) return options
  return pool.accepted_categories.map(code => options.find(option => option.code === code) ?? { code, name: code })
}

const deleteTarget = ref('')
const { remove, removing } = useRemove({
  api: ([id]) => deletePool(Number(id)),
  confirmText: () => t('nasub.pools.deleteConfirm', { name: deleteTarget.value }),
  onSuccess: async() => {
    if (table.rows.length === 1 && table.query.pageIndex > 1) table.query.pageIndex--
    await table.getList()
  }
})

function removeSite(row: PoolView) {
  if (!canDelete.value) return
  deleteTarget.value = row.name
  void remove(row.id)
}

const authLabels = {
  login: 'nasub.pools.loginPlatform',
  bearer: 'nasub.pools.bearerPlatform',
  legacy_token: 'nasub.pools.legacyPlatform'
}
const poolAuthMode = (row: PoolView): PoolAuthMode =>
  row.auth_mode ?? (row.login_mode === false && row.pat_set ? 'legacy_token' : 'login')

// ── 表单 ──────────────────────────────────────────────────────────
const form = reactive({ visible: false, id: 0, saved: null as PoolView | null, model: blank() })
const formRef = ref<FormInstance>()
const normalizedUrl = (url: string) => url.trim().replace(/\/+$/, '')
const addressChanged = computed(() => !!form.saved && normalizedUrl(form.model.base_url) !== normalizedUrl(form.saved.base_url))
const needsCredentials = computed(() => !form.saved?.pat_set || addressChanged.value || form.model.authMode !== poolAuthMode(form.saved))
const secretPlaceholder = computed(() => needsCredentials.value ? '' : t('nasub.pools.unchanged'))

/**
 * The same limits the backend holds a site to, said next to the field. The
 * form used to send whatever was typed: a blank name on a new site came back
 * as a toast, and on an existing one was taken as "keep the stored name"
 * while the dialog said 修改成功.
 *
 * Rebuilt whenever the language changes -- this page is kept alive, so
 * messages resolved once would stay in the language it was opened in.
 */
const rules = computed<FormRules>(() => ({
  // 触发器统一 ['blur', 'change']：el-input 每次键入都会走 change 校验，
  // 上一轮的红字随修正即时消失，不会残留到提交
  name: [
    { required: true, message: t('nasub.pools.rules.nameRequired'), trigger: ['blur', 'change'] },
    { max: 40, message: t('nasub.pools.rules.nameMax'), trigger: ['blur', 'change'] }
  ],
  base_url: [
    { required: true, message: t('nasub.pools.rules.urlRequired'), trigger: ['blur', 'change'] },
    { pattern: /^https?:\/\/[^\s/?#]+/i, message: t('nasub.pools.rules.urlShape'), trigger: ['blur', 'change'] },
    { validator: (_rule, _value, done) => done(addressChanged.value && form.model.authMode === 'legacy_token' ? new Error(t('nasub.pools.rules.legacyAddress')) : undefined) }
  ],
  patUser: [{ required: needsCredentials.value || !!form.model.patPass, whitespace: true, message: t('nasub.pools.credHalf'), trigger: 'blur' }],
  patPass: [{ required: needsCredentials.value || !!form.model.patUser, whitespace: true, message: t('nasub.pools.credHalf'), trigger: 'blur' }],
  token: [{ required: needsCredentials.value, whitespace: true, message: t('nasub.pools.rules.tokenRequired'), trigger: 'blur' }],
  newApiUser: [{ required: true, type: 'integer', min: 1, max: Number.MAX_SAFE_INTEGER, message: t('nasub.pools.rules.userIdRequired'), trigger: 'blur' }]
}))

function blank() {
  return { name: '', base_url: '', authMode: 'login' as PoolAuthMode, patUser: '', patPass: '', token: '', newApiUser: 1 as number | undefined }
}

function clearCredentials() {
  form.model.patUser = ''
  form.model.patPass = ''
  form.model.token = ''
}

function changeAuthMode() {
  clearCredentials()
  form.model.newApiUser = form.saved?.new_api_user || 1
  void nextTick(() => formRef.value?.clearValidate())
}

function clearClosedCredentials() {
  if (!form.visible) clearCredentials()
}

/** The dialog body stays mounted between opens, so last time's messages would still be on it. */
const showForm = () => {
  form.visible = true
  void nextTick(() => formRef.value?.clearValidate())
}

const openCreate = () => {
  form.id = 0
  form.saved = null
  form.model = blank()
  showForm()
}

const openEdit = async(row: PoolView) => {
  const res = await getPool(row.id)
  form.id = row.id
  form.saved = res.data
  form.model = {
    ...blank(),
    name: res.data.name,
    base_url: res.data.base_url,
    authMode: poolAuthMode(res.data),
    newApiUser: res.data.new_api_user || 1
  }
  showForm()
}

const save = async() => {
  if (formRef.value && !(await formRef.value.validate().then(() => true, () => false))) return
  // 改地址先当面确认（原表单底部复选框太容易漏看，保存被拒才知道）：
  // 取消则留在表单，确认后带上 confirm_address_change 再提交
  if (form.id && addressChanged.value) {
    try {
      await ElMessageBox.confirm(t('nasub.pools.addressConfirm'), {
        confirmButtonText: t('common.dialogConfirm'),
        cancelButtonText: t('common.dialogCancel'),
        type: 'warning'
      })
    } catch {
      return
    }
  }
  saving.value = true
  try {
    const { name, base_url, authMode, patUser, patPass, token, newApiUser } = form.model
    const model: PoolControl = {
      name, base_url, auth_mode: authMode, dialect: form.saved?.dialect || 'newapi',
      pat: '', confirm_address_change: addressChanged.value
    }
    if (authMode === 'bearer') {
      model.pat = token.trim()
      model.new_api_user = newApiUser
    } else if (authMode === 'login' && patUser && patPass) {
      model.pat = `${patUser}:${patPass}`
    }
    if (form.id) {
      await updatePool(form.id, model)
    } else {
      await addPool(model)
    }
    ElMessage.success(form.id ? t('common.editSuccess') : t('common.addSuccess'))
    form.visible = false
    await table.getList()
  } finally {
    saving.value = false
  }
}

// ── 启用/禁用（期间禁用开关，失败/取消都回读不错位） ───────────────
const toggling = ref<number | null>(null)

const toggleAccept = async(row: PoolView, acceptNew: boolean) => {
  if (!canEdit.value || toggling.value !== null) return
  toggling.value = row.id
  try {
    await updatePool(row.id, { accept_new: acceptNew })
    ElMessage.success(acceptNew ? t('nasub.pools.enableOk') : t('nasub.pools.disableOk'))
  } finally {
    await table.getList()
    toggling.value = null
  }
}
</script>

<style lang="scss" scoped>

:global(.pool-credentials-dialog) { max-width: 520px; }

.pool-list__header, .pool-list__tools, .pool-list__meta, .pool-list__tags {
  display: flex; align-items: center; flex-wrap: wrap; gap: 6px;
}
.pool-list__header {
  justify-content: space-between; gap: 12px; margin-bottom: 16px;
  h2 { margin: 0; font-size: 17px; }
  small { margin-inline-start: 4px; font-size: 14px; font-weight: 400; color: var(--el-text-color-secondary); }
}
.pool-list__tools .el-button + .el-button { margin: 0; }
.pool-list__filters {
  margin-bottom: 12px;
  .el-form-item { margin: 0 14px 6px 0; }
  .el-input { width: 180px; }
  .el-select { width: 130px; }
}
.pool-list__site, .pool-list__connection { min-width: 0; text-align: center; }
.pool-list__name { white-space: normal; height: auto; max-width: 100%; text-align: center; overflow-wrap: anywhere; font-weight: 600; }
.pool-list__meta, .pool-list__actor, .pool-list__address { font-size: 12px; color: var(--el-text-color-secondary); }
.pool-list__address { overflow-wrap: anywhere; }
.pool-list__meta { justify-content: center; line-height: 1.6; }
.pool-list__tags .el-tag {
  max-width: 100%; height: auto; min-height: 20px;
  white-space: normal; overflow-wrap: anywhere; line-height: 1.35;
}
.pool-list__delete { color: var(--el-color-danger); }
.pool-list__actions { display: inline-flex; align-items: center; gap: 9px; }
.pool-list__more-icon { transform: rotate(90deg); }
.el-input-number { width: 100%; }
.el-input-number :deep(.el-input__inner) { text-align: start; }
</style>
