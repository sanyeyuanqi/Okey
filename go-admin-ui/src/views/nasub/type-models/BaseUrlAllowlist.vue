<template>
  <div v-loading="loading" class="settings-panel">
    <div v-if="loadFailed" class="settings-toolbar">
      <el-alert :title="t('nasub.baseAllowlist.loadFailed')" type="error" :closable="false" show-icon />
      <el-button @click="load">{{ t('common.refresh') }}</el-button>
    </div>
    <template v-else-if="drafts.length">
      <div class="settings-toolbar">
        <el-alert :title="t('nasub.baseAllowlist.hint')" type="info" :closable="false" show-icon />
      </div>
      <div class="settings-grid">
        <section v-for="group in drafts" :key="group.code" class="settings-card" :aria-labelledby="`allow-title-${group.code}`">
          <header>
            <h2 :id="`allow-title-${group.code}`">{{ categoryNames[group.code] }}</h2>
            <code>{{ group.code }}</code>
          </header>
          <form class="settings-body" @submit.prevent="save(group)">
            <div v-for="(rule, index) in group.rules" :key="rule.id" class="address-rule">
              <el-input
                v-model="rule.text"
                :readonly="!canEdit"
                :disabled="group.saving"
                :aria-label="t('nasub.baseAllowlist.rule', { index: index + 1 })"
                :placeholder="examples[group.code]"
                required
              />
              <el-button
                v-if="canEdit"
                text
                type="danger"
                :disabled="group.saving"
                :aria-label="t('nasub.baseAllowlist.removeRule', { index: index + 1 })"
                @click="group.rules.splice(index, 1)"
              ><i class="ri-delete-bin-line" aria-hidden="true" /></el-button>
            </div>
            <p v-if="!group.rules.length" class="empty-rules">{{ t('nasub.baseAllowlist.empty') }}</p>
            <div v-if="canEdit" class="address-actions">
              <el-button :disabled="group.saving" @click="group.rules.push(newRule(''))">
                <i class="ri-add-line" aria-hidden="true" />{{ t('nasub.baseAllowlist.add') }}
              </el-button>
              <el-button native-type="submit" :type="dirty(group) ? 'primary' : 'default'" :disabled="group.saving || !dirty(group)" :loading="group.saving">
                {{ t('common.save') }}
              </el-button>
            </div>
          </form>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { getAddressRules, updateAddressRules, type AddressRules } from '@/api/nasub'

const props = defineProps<{ canEdit: boolean }>()
const { t } = useI18n()
const categoryNames = { aws_bedrock: 'AWS Bedrock', azure_gpt: 'Azure OpenAI' }
const examples = { aws_bedrock: 'bedrock-mantle.{region}.api.aws', azure_gpt: '*.openai.azure.com' }

let nextId = 0
const newRule = (text: string) => ({ id: ++nextId, text })
function draft({ code, patterns }: AddressRules) {
  return { code, saved: patterns, rules: patterns.map(newRule), saving: false }
}
type Draft = ReturnType<typeof draft>
const drafts = ref<Draft[]>([])
const loading = ref(false)
const loadFailed = ref(false)

function dirty(group: Draft) {
  return group.rules.length !== group.saved.length || group.rules.some((rule, i) => rule.text.trim() !== group.saved[i])
}

async function load() {
  if (loading.value) return
  loading.value = true
  loadFailed.value = false
  try {
    const { data } = await getAddressRules()
    drafts.value = data.categories.map(draft)
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

async function save(group: Draft) {
  if (!props.canEdit || group.saving || !dirty(group)) return
  group.saving = true
  try {
    const { data } = await updateAddressRules(group.code, group.rules.map(rule => rule.text.trim()))
    Object.assign(group, draft(data))
    ElMessage.success(t('nasub.baseAllowlist.saved'))
  } catch {
    // Server-side validation errors are shown by the request interceptor.
  } finally {
    group.saving = false
  }
}

onMounted(load)
</script>

<style scoped src="./region-settings.css"></style>
<style scoped>
.address-rule, .address-actions { display: flex; align-items: center; gap: 8px; }
.address-rule + .address-rule { margin-top: 8px; }
.address-actions { justify-content: space-between; flex-wrap: wrap; margin-top: 12px; }
.empty-rules { margin: 0; font-size: 13px; color: var(--ga-text-2); }
</style>
