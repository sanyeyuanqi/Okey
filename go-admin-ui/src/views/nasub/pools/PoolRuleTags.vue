<template>
  <el-tag
    v-for="value in values.slice(0, visibleCount)"
    :key="value"
    class="rule-tag"
    :title="value"
    size="small"
    :type="readonly ? 'primary' : 'info'"
    disable-transitions
  >
    {{ value }}
  </el-tag>
  <el-tag v-if="remaining.length && readonly" :title="remaining.join('\n')" size="small" disable-transitions>
    +{{ remaining.length }}
  </el-tag>
  <el-tooltip v-else-if="remaining.length" placement="bottom" effect="light" :persistent="false">
    <template #content>
      <div class="remaining-tags">
        <el-tag v-for="value in remaining" :key="value" size="small" type="info" disable-transitions>
          {{ value }}
        </el-tag>
      </div>
    </template>
    <el-tag size="small" type="info" disable-transitions>+{{ remaining.length }}</el-tag>
  </el-tooltip>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ values: string[]; readonly?: boolean }>()
const visibleCount = 2
const remaining = computed(() => props.values.slice(visibleCount))
</script>

<style scoped>
.rule-tag { flex-shrink: 1; min-width: 0; }
.rule-tag :deep(.el-tag__content) { overflow: hidden; text-overflow: ellipsis; }
.remaining-tags { display: flex; flex-wrap: wrap; gap: 4px; max-width: min(420px, 80vw); max-height: 35vh; overflow: auto; }
</style>
