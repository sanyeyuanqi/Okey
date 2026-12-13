<template>
  <PageContainer card class="administrators-page">
    <AdminAccountsPanel standalone />
  </PageContainer>
</template>

<script setup lang="ts">
import PageContainer from '@/components/PageContainer/index.vue'
import AdminAccountsPanel from '@/components/accounts/AdminAccountsPanel.vue'

defineOptions({ name: 'SysAdminAccounts' })
</script>

<style lang="scss" scoped>
.administrators-page {
  :deep(.page-container__body) {
    min-height: calc(100vh - 130px);
    border-radius: 14px;
    border-color: var(--ga-border-light);
  }
}
</style>
