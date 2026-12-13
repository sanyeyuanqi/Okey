<template>
  <el-dialog
    v-model="form.visible"
    :title="form.title"
    width="min(440px, calc(100vw - 32px))"
    append-to-body
    :close-on-click-modal="false"
    :close-on-press-escape="!form.submitting"
    :show-close="!form.submitting"
  >
    <el-form :id="formId" :ref="form.bindFormRef" :model="form.model" :rules="form.rules" :disabled="form.submitting" label-position="top" @submit.prevent="submit">
      <el-form-item :label="t('nasub.modelPlatforms.categoryName')" prop="name">
        <el-input v-model="form.model.name" :aria-label="t('nasub.modelPlatforms.categoryName')" maxlength="80" />
      </el-form-item>
      <el-form-item :label="t('nasub.modelPlatforms.categoryCode')" prop="code">
        <el-input v-model="form.model.code" :aria-label="t('nasub.modelPlatforms.categoryCode')" :readonly="form.isEdit" maxlength="64" />
      </el-form-item>
      <p v-if="form.isEdit" class="category-edit-hint">{{ t('nasub.modelPlatforms.editCategoryHint') }}</p>
    </el-form>
    <template #footer>
      <el-button :disabled="form.submitting" @click="form.close">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" native-type="submit" :form="formId" :disabled="form.isEdit && !changed" :loading="form.submitting">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { createPlatformCategory, renameModelCategory } from '@/api/nasub'
import { useForm } from '@/composables'

const props = defineProps<{ platformId: number }>()
const emit = defineEmits<{ created: []; renamed: [code: string, name: string] }>()
const { t } = useI18n()
const formId = useId()
type Category = { code: string; name: string }
const initialName = ref('')

const form = useForm({
  defaultModel: () => ({ name: '', code: '' }),
  title: {
    create: computed(() => t('nasub.modelPlatforms.createCategory')),
    edit: computed(() => t('nasub.modelPlatforms.editCategory'))
  },
  rules: computed(() => ({
    name: [{ required: true, whitespace: true, message: t('nasub.modelPlatforms.categoryNameRequired'), trigger: 'blur' }],
    code: [{
      validator: (_rule: unknown, value: string) => /^[a-z][a-z0-9_-]{0,63}$/i.test(value.trim()) ||
        new Error(t('nasub.modelPlatforms.categoryCodeInvalid')),
      trigger: 'blur'
    }]
  })),
  api: {
    add: ({ name, code }) => createPlatformCategory(props.platformId, { name: name.trim(), code: code.trim().toLowerCase() }),
    update: ({ code, name }) => renameModelCategory(code, name.trim())
  },
  onSuccess: ({ code, name }) => {
    if (form.isEdit) emit('renamed', code, name.trim())
    else emit('created')
  }
})

const changed = computed(() => form.model.name.trim() !== initialName.value)

function submit() {
  if (!form.isEdit || changed.value) void form.submit()
}

function openEdit({ code, name }: Category) {
  initialName.value = name
  void form.openEdit({ code, name })
}

defineExpose({ openCreate: form.openCreate, openEdit })
</script>

<style scoped>
.category-edit-hint { margin: 0; color: var(--ga-text-3); font-size: 13px; line-height: 1.5; }
</style>
