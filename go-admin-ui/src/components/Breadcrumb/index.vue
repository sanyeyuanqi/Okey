<template>
  <el-breadcrumb class="app-breadcrumb" separator="/">
    <transition-group name="breadcrumb">
      <el-breadcrumb-item v-for="(item,index) in levelList" :key="item.path">
        <span v-if="item.redirect==='noRedirect'||index==levelList.length-1" class="no-redirect">{{ routeTitle(item) }}</span>
        <a v-else @click.prevent="handleLink(item)">{{ routeTitle(item) }}</a>
      </el-breadcrumb-item>
    </transition-group>
  </el-breadcrumb>
</template>

<script>
import { compile } from 'path-to-regexp'
import { routeTitle } from '@/lang/backend'

export default {
  data() {
    return {
      levelList: null
    }
  },
  watch: {
    $route(route) {
      // if you go to the redirect page, do not update the breadcrumbs
      if (route.path.startsWith('/redirect/')) {
        return
      }
      this.getBreadcrumb()
    }
  },
  created() {
    this.getBreadcrumb()
  },
  methods: {
    // The breadcrumb reads $route.matched, which is vue-router's own matcher
    // state -- not the Pinia menu tree. Anything that translated by rewriting
    // the store would change the sidebar and leave the breadcrumb in the old
    // language, which is the kind of half-applied switch nobody notices in
    // review. Translating at render time cannot go out of step.
    routeTitle,
    getBreadcrumb() {
      this.levelList = this.$route.matched.filter(({ meta }) =>
        meta && meta.breadcrumb !== false && (meta.title || meta.titleKey)
      )
    },
    pathCompile(path) {
      // To solve this problem https://github.com/PanJiaChen/vue-element-admin/issues/561
      const { params } = this.$route
      var toPath = compile(path)
      return toPath(params)
    },
    handleLink(item) {
      const { redirect, path } = item
      if (redirect) {
        this.$router.push(redirect)
        return
      }
      this.$router.push(this.pathCompile(path))
    }
  }
}
</script>

<style lang="scss" scoped>
.app-breadcrumb.el-breadcrumb {
  display: flex;
  align-items: center;
  min-width: 0;
  margin: 0;
  font-size: 13px;
  line-height: 1.4;

  :deep(.el-breadcrumb__item) {
    display: flex;
    align-items: center;
    min-width: 0;
  }

  :deep(.el-breadcrumb__inner) {
    min-width: 0;
    overflow: hidden;
    color: var(--ga-text-2);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  :deep(.el-breadcrumb__inner a) {
    color: inherit;
    font-weight: 500;
  }

  :deep(.el-breadcrumb__inner a:hover) {
    color: var(--el-color-primary);
  }

  :deep(.el-breadcrumb__separator) {
    margin-inline: 8px;
    color: var(--ga-text-3);
    font-weight: 400;
  }

  .no-redirect {
    cursor: text;
  }

  :deep(.el-breadcrumb__item:last-child .el-breadcrumb__inner) {
    color: var(--ga-text-1);
    font-size: 14px;
    font-weight: 650;
  }
}
</style>
