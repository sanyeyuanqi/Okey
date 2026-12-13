<template>
  <el-dialog
    v-model="open"
    :title="$t('profile.password.title')"
    width="min(440px, calc(100vw - 24px))"
    append-to-body
    :close-on-click-modal="false"
    :before-close="requestClose"
    @close="reset"
  >
    <div class="password-panel">
      <p class="password-hint">{{ $t('profile.password.hint') }}</p>
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @submit.prevent="submit">
        <el-form-item :label="$t('profile.password.old')" prop="oldPassword">
          <el-input
            id="current-password"
            v-model="form.oldPassword"
            :placeholder="$t('profile.password.oldPlaceholder')"
            type="password"
            autocomplete="current-password"
            show-password
            :disabled="saving"
          />
        </el-form-item>
        <el-form-item :label="$t('profile.password.new')" prop="newPassword">
          <el-input
            id="new-password"
            v-model="form.newPassword"
            :placeholder="$t('profile.password.newPlaceholder')"
            type="password"
            autocomplete="new-password"
            show-password
            :disabled="saving"
          />
        </el-form-item>
        <el-form-item :label="$t('profile.password.confirm')" prop="confirmPassword">
          <el-input
            id="confirm-password"
            v-model="form.confirmPassword"
            :placeholder="$t('profile.password.confirmPlaceholder')"
            type="password"
            autocomplete="new-password"
            show-password
            :disabled="saving"
          />
        </el-form-item>
        <div class="password-actions">
          <el-button :disabled="saving" @click="open = false">{{ $t('common.dialogCancel') }}</el-button>
          <el-button type="primary" native-type="submit" :loading="saving">{{ $t('profile.password.submit') }}</el-button>
        </div>
      </el-form>
    </div>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import { updateUserPwd } from '@/api/admin/sys-user'
import { useUserStore } from '@/stores/user'
import { resetRouter } from '@/router'
import { msgSuccess } from '@/utils/message'

defineOptions({ name: 'ChangePasswordDialog' })
const open = defineModel<boolean>({ required: true })

const { t } = useI18n()
const router = useRouter()
const userStore = useUserStore()
const formRef = ref<FormInstance>()
const saving = ref(false)
const form = reactive({ oldPassword: '', newPassword: '', confirmPassword: '' })
const rules = computed<FormRules>(() => ({
  oldPassword: [{ required: true, message: t('profile.password.rules.oldRequired'), trigger: 'blur' }],
  newPassword: [
    { required: true, message: t('profile.password.rules.newRequired'), trigger: 'blur' },
    { validator: (_rule, value: string, done) => {
      done(value && (value.length < 6 || value.length > 20) ? new Error(t('profile.password.rules.length')) : undefined)
    }, trigger: 'blur' },
    { validator: (_rule, value, done) => {
      done(value && value === form.oldPassword ? new Error(t('profile.password.rules.sameAsOld')) : undefined)
    }, trigger: 'blur' }
  ],
  confirmPassword: [
    { required: true, message: t('profile.password.rules.confirmRequired'), trigger: 'blur' },
    { validator: (_rule, value, done) => {
      done(value !== form.newPassword ? new Error(t('profile.password.rules.mismatch')) : undefined)
    }, trigger: 'blur' }
  ]
}))

function requestClose(done: () => void) {
  if (!saving.value) done()
}

function reset() {
  Object.assign(form, { oldPassword: '', newPassword: '', confirmPassword: '' })
  formRef.value?.clearValidate()
}

async function submit() {
  if (saving.value || !formRef.value) return
  saving.value = true
  try {
    const valid = await formRef.value.validate().catch(() => false)
    if (!valid) return
    await updateUserPwd(form.oldPassword, form.newPassword)
    reset()
    msgSuccess(t('profile.password.success'))
    await userStore.LogOut()
    resetRouter()
    await router.replace('/login')
    open.value = false
  } catch {
    // The request interceptor already displays API errors; keep the form available for retry.
  } finally {
    saving.value = false
  }
}
</script>

<style lang="scss" scoped>
.password-panel {
  .password-hint {
    margin: 0 0 18px;
    color: var(--ga-text-2);
    line-height: 1.6;
  }

  .password-actions {
    display: flex;
    justify-content: flex-end;
    padding-top: 6px;
  }
}
</style>
