<template>
  <PageContainer card class="accounts-page">
    <header class="accounts-header">
      <div>
        <h1>{{ $t('admin.accounts.title') }}</h1>
      </div>
      <el-button v-if="canManageRoles" @click="router.push('/admin/sys-role')">
        <i class="ri-shield-keyhole-line" aria-hidden="true" />
        {{ $t('admin.accounts.permissions') }}
      </el-button>
    </header>
    <AdminAccountsPanel v-if="canManageAdmins" />
    <el-empty v-else :description="$t('admin.accounts.noAccess')" />
  </PageContainer>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '@/stores/user'
import PageContainer from '@/components/PageContainer/index.vue'
import AdminAccountsPanel from '@/components/accounts/AdminAccountsPanel.vue'

defineOptions({ name: 'SysUserManage' })

const router = useRouter()
const user = useUserStore()
const canManageAdmins = computed(() => user.roles.includes('admin') || user.permisaction.some(p => ['*:*:*', 'admin:sysUser:list'].includes(p)))
const canManageRoles = computed(() => router.hasRoute('SysRoleManage'))
</script>

<style lang="scss" scoped>
.accounts-page {
  :deep(.page-container__body) {
    min-height: calc(100vh - 130px);
    border-radius: 14px;
  }
}
.accounts-header {
  display: flex;
  gap: 20px;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 20px;

  h1 { margin: 0; color: var(--ga-text-1); font-size: 22px; line-height: 32px; }
  .el-button { flex-shrink: 0; }
  i { margin-right: 6px; }
}
@media (max-width: 767px) {
  .accounts-header { flex-direction: column; gap: 12px; }
}
</style>
