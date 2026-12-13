<template>
  <el-dialog
    v-model="visible"
    :title="supplier ? `${$t('nasub.users.channelManage')} · ${supplier.username}` : $t('nasub.users.channelManage')"
    width="960px"
    top="6vh"
    append-to-body
    destroy-on-close
    class="ga-dlg supplier-supplies-dialog"
  >
    <SuppliesPanel v-if="supplier" :user-id="supplier.userId" :allow-detail="false" readonly />
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'

import SuppliesPanel from '@/components/nasub/SuppliesPanel.vue'
import type { SupplierView } from '@/api/nasub'

/**
 * 「渠道管理」弹窗（供应商管理页 / 工作台子供应商管理页共用）：不再自持
 * 一份主表实现，直接复用 SuppliesPanel 展示该供应商名下的批次汇总，
 * 保证各入口逻辑永远一致；destroy-on-close 让每次打开都按当前供应商
 * 重挂载重查。
 */
const props = defineProps<{ visible: boolean; supplier: SupplierView | null }>()
const emit = defineEmits<{ 'update:visible': [value: boolean] }>()

const visible = ref(props.visible)
watch(() => props.visible, v => { visible.value = v })
watch(visible, v => {
  emit('update:visible', v)
})
</script>
