<template>
  <PageContainer>
    <ChannelViews />
  </PageContainer>
</template>

<script setup lang="ts">
import PageContainer from '@/components/PageContainer/index.vue'
import ChannelViews from '@/components/nasub/ChannelViews.vue'

defineOptions({ name: 'NaSubAdminChannels' })
</script>
