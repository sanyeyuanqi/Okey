<template>
  <div class="dashboard-container">
    <BoardPanel />
  </div>
</template>

<script setup lang="ts">
import BoardPanel from './board/BoardPanel.vue'

/**
 * The home page: the platform data board (classic mode). The old welcome
 * page with per-role shortcuts is gone — the board is the whole page. Its
 * numbers come from the backend's cached package (the worker syncs the
 * sites on a timer; the page only ever reads that cache), refreshed by a
 * versioned poll inside BoardPanel.
 *
 * 看板对所有角色可见（含 nasub_portal / nasub_portal_master /
 * nasub_portal_sub）：后端 /board 已不挂 SupplierGuard，portal 角色的
 * Casbin 策略授了 GET；轮询不再持续失败。
 */
defineOptions({ name: 'Dashboard' })
</script>

<style lang="scss" scoped>
.dashboard-container {
  box-sizing: border-box;
  container: dashboard / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  width: 100%;
  min-height: calc(100dvh - var(--ga-layout-header-h));
  padding: clamp(12px, 1.25vw, 20px);
}
</style>
