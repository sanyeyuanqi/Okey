<template>
  <section>
    <el-row :gutter="16">
      <!-- 母表：供应商类型（渠道类型目录 + 白名单状态） -->
      <el-col :span="8" :xs="24">
        <el-card shadow="never">
          <template #header>
            <div class="panel-header">
              <span>{{ $t('nasub.typeModels.typeList') }}</span>
            </div>
          </template>
          <el-table
            ref="typeTable"
            :data="typeRows"
            row-key="id"
            max-height="440"
            highlight-current-row
            @current-change="onCurrentChange"
          >
            <el-table-column prop="name" :label="$t('nasub.typeModels.type')" min-width="110" />
            <el-table-column :label="$t('nasub.typeModels.models')" width="120" align="center">
              <template #default="{ row }">
                <el-tag v-if="row.models" type="info" disable-transitions>
                  {{ row.disabled > 0 ? `${row.models.length - row.disabled}/${row.models.length}` : row.models.length }}
                </el-tag>
                <el-tag v-else type="warning" disable-transitions>{{ $t('nasub.typeModels.unconfigured') }}</el-tag>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>

      <!-- 子表：所选类型的模型清单。users 列表同款 ProTable（搜索卡片 +
           表格卡片）；每个改动即时落库，没有草稿也没有保存按钮。清单只
           增不删：不要的模型停用即可，随时可启用 -->
      <el-col :span="16" :xs="24">
        <ProTable :table="table" row-key="name" selection :actions-width="80">
          <template #search>
            <el-form-item :label="$t('nasub.typeModels.model')">
              <el-input v-model="table.query.name" clearable />
            </el-form-item>
            <el-form-item :label="$t('nasub.typeModels.status')">
              <el-select v-model="table.query.enabled" clearable>
                <el-option :label="$t('nasub.typeModels.statusOn')" value="enabled" />
                <el-option :label="$t('nasub.typeModels.statusOff')" value="disabled" />
              </el-select>
            </el-form-item>
          </template>

          <template #toolbar>
            <el-button
              v-permisaction="['nasub:type-models:edit']"
              type="primary"
              @click="openAdd"
            >{{ $t('common.add') }}</el-button>
            <el-button
              v-permisaction="['nasub:type-models:edit']"
              type="primary"
              plain
              :disabled="table.multiple"
              @click="batchSet(true)"
            >{{ $t('nasub.typeModels.batchEnable') }}</el-button>
            <el-button
              v-permisaction="['nasub:type-models:edit']"
              type="warning"
              plain
              :disabled="table.multiple"
              @click="batchSet(false)"
            >{{ $t('nasub.typeModels.batchDisable') }}</el-button>
            <!-- 当前类型随工具条展示（左侧高亮行之外，右栏也自明身份） -->
            <span class="panel-title">{{ current?.name }}</span>
            <el-tag v-if="current?.category" size="small" type="info" disable-transitions>
              {{ t(`nasub.typeModels.providerCategory.${current.category}`) }}
            </el-tag>
          </template>

          <el-table-column :label="$t('nasub.typeModels.model')" prop="name" min-width="200" show-overflow-tooltip />
          <el-table-column :label="$t('nasub.typeModels.status')" width="90">
            <template #default="{ row }">
              <el-switch
                v-permisaction="['nasub:type-models:edit']"
                :model-value="row.enabled"
                :disabled="toggling"
                @change="toggle(row, $event as boolean)"
              />
            </template>
          </el-table-column>

          <template #actions="{ row }">
            <el-button
              v-permisaction="['nasub:type-models:edit']"
              link
              type="primary"
              @click="openEdit(row)"
            >{{ $t('common.edit') }}</el-button>
          </template>

          <template #empty>
            <el-empty :description="$t(current?.catalogOnly ? 'nasub.typeModels.catalogEmpty' : 'nasub.typeModels.emptyHint')" />
          </template>
        </ProTable>
      </el-col>
    </el-row>

    <!-- 新增模型：逗号分隔批量；确定即落库，新模型默认启用。
         Escape 不直接关窗：批量输入半截误触不丢内容 -->
    <el-dialog
      v-model="add.visible"
      :title="$t('nasub.typeModels.addTitle')"
      width="440px"
      top="6vh"
      append-to-body
      :close-on-click-modal="false"
      :close-on-press-escape="false"
      class="ga-dlg"
    >
      <el-form :model="add.model" label-width="auto" @submit.prevent>
        <el-form-item :label="$t('nasub.typeModels.model')" required>
          <el-input
            v-model="add.model.names"
            :placeholder="$t('nasub.typeModels.addPh')"
            @keyup.enter="confirmAdd"
          />
          <!-- 确定键为何不可点：输入了内容但不合法时当面说清 -->
          <div v-if="add.model.names.trim() && !addReady" class="form-hint hint-bad">
            {{ $t('nasub.typeModels.modelInvalid') }}
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="add.visible = false">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="persisting" :disabled="!addReady" @click="confirmAdd">
          {{ $t('common.dialogConfirm') }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 修改模型（就地改名）：重名/空白拦在确定键上，确定即落库；改名不
         改变启停状态（停用中的模型改名后仍停用） -->
    <el-dialog
      v-model="edit.visible"
      :title="$t('nasub.typeModels.editTitle')"
      width="440px"
      top="6vh"
      append-to-body
      :close-on-click-modal="false"
      :close-on-press-escape="false"
      class="ga-dlg"
    >
      <el-form :model="edit.model" label-width="auto" @submit.prevent>
        <el-form-item :label="$t('nasub.typeModels.model')" required>
          <!-- 128 上限与后端 validModelName 对齐，show-word-limit 写在框上 -->
          <el-input v-model="edit.model.name" maxlength="128" show-word-limit @keyup.enter="confirmEdit" />
          <div v-if="editDup" class="form-hint hint-bad">{{ $t('nasub.typeModels.editDup') }}</div>
          <div v-else-if="editInvalid" class="form-hint hint-bad">{{ $t('nasub.typeModels.modelInvalid') }}</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="edit.visible = false">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="persisting" :disabled="!editReady" @click="confirmEdit">
          {{ $t('common.dialogConfirm') }}
        </el-button>
      </template>
    </el-dialog>

  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'

import ProTable from '@/components/ProTable/index.vue'
import { useTable } from '@/composables'
import type { ApiResponse, PageResult } from '@/types/api'
import { CHANNEL_TYPE_CATALOG, modelCategoryName, PROVIDER_CATEGORY_ORDER, type ProviderCategory } from '@/constants/nasubChannelTypes'
import { listConfigurableModels, saveTypeModels } from '@/api/nasub'

const { t } = useI18n()

// ── 母表行：目录类型 + 白名单状态（null = 未配置，模板不限） ─────
type ModelKey = number | string

interface TypeRow {
  id: ModelKey
  name: string
  category?: ProviderCategory
  models: string[] | null
  disabled: number
  catalogOnly: boolean
}

const whitelist = ref(new Map<ModelKey, string[]>())
const disabledMap = ref(new Map<ModelKey, Set<string>>())
const supplementaryTypes = ref<{ id: string; name: string }[]>([])
const displayNames = ref(new Map<number, string>())

async function load() {
  const res = await listConfigurableModels()
  const map = new Map<ModelKey, string[]>()
  const off = new Map<ModelKey, Set<string>>()
  const supplementary: { id: string; name: string }[] = []
  const names = new Map<number, string>()
  for (const item of res.data ?? []) {
    const id = 'code' in item ? item.code : item.channelType
    map.set(id, item.models.split(',').map(s => s.trim()).filter(Boolean))
    off.set(id, new Set(item.disabled.split(',').map(s => s.trim()).filter(Boolean)))
    if ('code' in item) supplementary.push({ id: item.code, name: item.name })
    else if (item.displayName) names.set(item.channelType, item.displayName)
  }
  whitelist.value = map
  disabledMap.value = off
  supplementaryTypes.value = supplementary
  displayNames.value = names
}

const typeRows = computed<TypeRow[]>(() => [
  ...PROVIDER_CATEGORY_ORDER.flatMap(category =>
    CHANNEL_TYPE_CATALOG.filter(ty => ty.category === category && !supplementaryTypes.value.some(item => item.id === ty.code)).map(ty => {
      const models = whitelist.value.get(ty.id) ?? null
      return {
        id: ty.id, name: displayNames.value.get(ty.id) ?? modelCategoryName(ty, t), category,
        models: models?.length ? models : null,
        disabled: models ? disabledMap.value.get(ty.id)?.size ?? 0 : 0,
        catalogOnly: false
      }
    })
  ),
  ...supplementaryTypes.value.map(({ id, name }) => {
    const models = whitelist.value.get(id) ?? null
    return {
      id, name, models,
      disabled: models ? disabledMap.value.get(id)?.size ?? 0 : 0,
      catalogOnly: true
    }
  })
])

// ── 选中与当前清单：改动即时落库，左边换行即换清单 ────────────────
const typeTable = ref()
const currentId = ref<ModelKey>(CHANNEL_TYPE_CATALOG[0]?.id ?? 0)
// 当前类型的清单（全量名单）：表格数据与新增/改名的基底，落库成功后随
// 白名单一起刷新；停用名单是它的子集状态（只停用、不删除）
const models = ref<string[]>([])

const current = computed(() => typeRows.value.find(r => r.id === currentId.value))

const disabledOf = (id: ModelKey) => disabledMap.value.get(id) ?? new Set<string>()

function syncModels() {
  models.value = [...(whitelist.value.get(currentId.value) ?? [])]
}

// ── 子表（ProTable）：清单在前端，接口按查询词/状态过滤后切页——表格的
//    搜索/分页/勾选/加载态全部由 ProTable 驱动，与本页其余部分无异 ──
const table = useTable<{ name: string; enabled: boolean }, { name?: string; enabled?: string }>({
  api: async q => {
    const kw = (q.name || '').trim().toLowerCase()
    const off = disabledOf(currentId.value)
    let rows = models.value.map(n => ({ name: n, enabled: !off.has(n) }))
    if (kw) rows = rows.filter(r => r.name.toLowerCase().includes(kw))
    if (q.enabled === 'enabled') rows = rows.filter(r => r.enabled)
    if (q.enabled === 'disabled') rows = rows.filter(r => !r.enabled)
    const start = (q.pageIndex - 1) * q.pageSize
    return {
      data: {
        list: rows.slice(start, start + q.pageSize),
        count: rows.length
      }
    } as ApiResponse<PageResult<{ name: string; enabled: boolean }>>
  },
  idKey: 'name',
  // 状态筛选默认「启用」：清单只增不删，停用的是少数，默认视图给在用的；
  // 要看停用的切下拉或清空（undefined = 不过滤）
  defaultQuery: () => ({ name: undefined, enabled: 'enabled' }),
  immediate: false
})

async function onCurrentChange(row: TypeRow | null) {
  if (!row || row.id === currentId.value) return
  currentId.value = row.id
  syncModels()
  // 换类型即换清单：回到第一页，上一型的筛选词不再有意义
  await table.search()
}

// ── 落库：写接口只有全量保存一种，每个改动即时提交（全量名单 + 停用
//    名单） ────────────────────────────────────────────────────────
const persisting = ref(false)

defineExpose({ persisting })

// 后端拒绝全部停用（至少留一个启用）：停满就地拦下，不去碰接口
function ensureNotAllDisabled(next: Set<string>) {
  if (next.size >= models.value.length) {
    ElMessage.warning(t('nasub.typeModels.lastEnabled'))
    return false
  }
  return true
}

async function persist(list: string[], disabled: string[]) {
  const channelType = currentId.value
  persisting.value = true
  try {
    const { data } = await saveTypeModels(channelType, { models: list.join(','), disabled: disabled.join(',') })
    // 换掉整张白名单触发母表计数刷新，再同步当前清单、重查当前页
    const nextWl = new Map(whitelist.value)
    nextWl.set(channelType, data ? data.models.split(',').filter(Boolean) : [...list])
    whitelist.value = nextWl
    const nextOff = new Map(disabledMap.value)
    nextOff.set(channelType, new Set(data ? data.disabled.split(',').filter(Boolean) : disabled))
    disabledMap.value = nextOff
    if (channelType !== currentId.value) return
    syncModels()
    // 停用/筛选把当前页挤空时拨回第一页（useTable 不管页码越界）：按当前
    // 搜索词与状态过滤数一遍可见行
    const kw = (table.query.name || '').trim().toLowerCase()
    const off = disabledOf(currentId.value)
    const remain = models.value
      .filter(n => !kw || n.toLowerCase().includes(kw))
      .filter(n => table.query.enabled !== 'enabled' || !off.has(n))
      .filter(n => table.query.enabled !== 'disabled' || off.has(n)).length
    const maxPage = Math.max(1, Math.ceil(remain / table.query.pageSize))
    if (table.query.pageIndex > maxPage) table.query.pageIndex = maxPage
    await table.getList()
  } finally {
    persisting.value = false
  }
}

// ── 子表操作：新增/编辑走弹窗；启停（单个开关/批量）即时落库，清单
//    不提供删除 ────────────────────────────────────────────────────

// 新增（逗号分隔批量，新模型默认启用）
const add = reactive({ visible: false, model: { names: '' }})

const addParts = computed(() =>
  add.model.names.split(',').map(s => s.trim()).filter(Boolean))

// 确定键常备禁用（users 弹窗模式）：名字为空、带空白或超过后端上限
// （validModelName 的 128）时不可提交，而不是提交后再弹错误——错误在
// 输入时就写在键上
const MODEL_NAME_MAX = 128

const addReady = computed(() =>
  addParts.value.length > 0 && addParts.value.every(n => !/\s/.test(n) && n.length <= MODEL_NAME_MAX))

const openAdd = () => {
  add.model.names = ''
  add.visible = true
}

function confirmAdd() {
  if (!addReady.value) return
  const names = addParts.value
  const addedNames: string[] = []
  const dups: string[] = []
  for (const n of names) {
    if (!models.value.includes(n)) {
      addedNames.push(n)
    } else {
      dups.push(n)
    }
  }
  if (dups.length > 0) {
    ElMessage.warning(t('nasub.typeModels.addDup', { names: dups.join(', ') }))
  }
  if (addedNames.length === 0) return
  void (async() => {
    const nextList = [...models.value, ...addedNames]
    // 新模型默认启用：停用名单原样带回（新名字不在其中）
    await persist(nextList, nextList.filter(n => disabledOf(currentId.value).has(n)))
    ElMessage.success(t('nasub.typeModels.addOk', { n: addedNames.length }))
    add.visible = false
  })()
}

// 修改（就地改名，保持原位置与启停状态）：重名与原名都拦在确定键上
const edit = reactive({ visible: false, original: '', model: { name: '' }})

const editDup = computed(() => {
  const name = edit.model.name.trim()
  return name !== edit.original && models.value.includes(name)
})

// 除重名外的不合法（空白/逗号/超长）：红字当面写明，别让确定键无声变灰
const editInvalid = computed(() => {
  const name = edit.model.name.trim()
  return name !== '' && (/[\s,]/.test(name) || name.length > MODEL_NAME_MAX)
})

const editReady = computed(() => {
  const name = edit.model.name.trim()
  return name !== '' && !/[\s,]/.test(name) && name.length <= MODEL_NAME_MAX && !editDup.value
})

const openEdit = (row: { name: string }) => {
  edit.original = row.name
  edit.model.name = row.name
  edit.visible = true
}

function confirmEdit() {
  if (!editReady.value) return
  const name = edit.model.name.trim()
  const off = disabledOf(currentId.value)
  // 改名不改状态：原名在停用名单里就跟着挪到新名下
  const nextOff = new Set(off)
  if (off.has(edit.original)) {
    nextOff.delete(edit.original)
    nextOff.add(name)
  }
  void (async() => {
    const nextList = models.value.map(n => (n === edit.original ? name : n))
    await persist(nextList, nextList.filter(n => nextOff.has(n)))
    ElMessage.success(t('common.editSuccess'))
    edit.visible = false
  })()
}

// ── 启停：开关与批量共用一条落库路径，
//    期间禁用开关，失败/取消都回读不错位 ──────────────────────────
const toggling = ref(false)

// 停用名单按清单序落库（后端也会收敛，这里保持口径一致）
function orderedDisabled(next: Set<string>) {
  return models.value.filter(n => next.has(n))
}

function toggle(row: { name: string }, enabled: boolean) {
  const next = new Set(disabledOf(currentId.value))
  if (enabled) next.delete(row.name)
  else next.add(row.name)
  if (!ensureNotAllDisabled(next)) return
  void (async() => {
    toggling.value = true
    try {
      await persist(models.value, orderedDisabled(next))
      ElMessage.success(enabled ? t('nasub.typeModels.enableOk', { name: row.name }) : t('nasub.typeModels.disableOk', { name: row.name }))
    } finally {
      toggling.value = false
    }
  })()
}

// ── 批量启停（勾选行；已在目标态的行跳过） ─────────────────────────
function batchSet(enabled: boolean) {
  const targets = table.selection.filter(r => r.enabled !== enabled).map(r => r.name)
  if (targets.length === 0 || persisting.value) return
  const next = new Set(disabledOf(currentId.value))
  for (const n of targets) {
    if (enabled) next.delete(n)
    else next.add(n)
  }
  if (!ensureNotAllDisabled(next)) return
  void (async() => {
    toggling.value = true
    try {
      await persist(models.value, orderedDisabled(next))
      ElMessage.success(enabled ? t('nasub.typeModels.batchEnableOk', { n: targets.length }) : t('nasub.typeModels.batchDisableOk', { n: targets.length }))
    } finally {
      toggling.value = false
    }
  })()
}

onMounted(async() => {
  await load()
  syncModels()
  typeTable.value?.setCurrentRow(typeRows.value[0] ?? null)
  await table.search()
})
</script>

<style lang="scss" scoped>
.panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

// 工具条里的当前类型名：按钮主次之外的身份标识（ProTable 工具条
// row-reverse 右对齐，markup 越靠后越靠左）
.panel-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--el-text-color-regular);
  font-weight: 600;
}

.hint-bad { color: var(--el-color-danger); }

.form-hint { color: var(--el-text-color-secondary); font-size: 12px; line-height: 1.4; }
</style>
