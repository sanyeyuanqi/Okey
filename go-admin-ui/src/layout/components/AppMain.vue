<template>
  <section class="app-main" :style="appMainStyle">
    <router-view-keep-alive transition="fade-transform" />
  </section>
</template>

<script>
import { mapState } from 'pinia'
import RouterViewKeepAlive from './RouterViewKeepAlive'
import { useSettingsStore } from '@/stores/settings'
import { useAppStore } from '@/stores/app'
import { useTagsViewStore } from '@/stores/tagsView'

export default {
  name: 'AppMain',
  components: { RouterViewKeepAlive },
  computed: {
    ...mapState(useSettingsStore, ['fixedHeader', 'tagsView']),
    ...mapState(useAppStore, ['device']),
    appMainStyle() {
      // Must agree with layout/index.vue on when the tab strip exists; the two
      // reading different conditions is what leaves a blank strip under the
      // navbar.
      const showsTags = this.tagsView && this.device !== 'mobile'
      const headerHeight = `calc(var(--ga-header-h) + ${showsTags ? 40 : 0}px)`
      return {
        '--ga-layout-header-h': headerHeight,
        paddingTop: this.fixedHeader ? headerHeight : undefined
      }
    }
  },
  watch: {
    $route: {
      immediate: true,
      handler(route) {
        if (this.device === 'mobile') return
        const tags = useTagsViewStore()
        // Preserve the tab container's cached pages when navigating away.
        const entry = route.matched.find(record => record.meta.sidebarEntry)
        if (entry) tags.addCachedView(entry)
        // The desktop tab bar normally registers the visited page for keep-alive.
        if (!this.tagsView) tags.addCachedView(route)
      }
    }
  }
}
</script>

<style lang="scss" scoped>
.app-main {
  min-height: 100vh;
  width: 100%;
  position: relative;
  overflow: hidden;
  background-color: var(--ga-bg-body);
}
</style>
