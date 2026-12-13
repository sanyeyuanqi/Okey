<template>
  <!--
    is-collapsed, not collapse: `collapse` is a Tailwind utility name, and v4
    generates utilities on demand from whatever words it finds in the source.
    Writing the class here is what made it emit `.collapse{visibility:collapse}`
    in the utilities layer -- and since nothing in this file sets visibility,
    that rule had no competitor and hid the whole logo the moment the rail
    collapsed. Element and image were still laid out, which is why it read as an
    empty box rather than a missing element.
  -->
  <div class="sidebar-logo-container" :class="{'is-collapsed':collapse}">
    <transition name="sidebarLogoFade">
      <router-link :key="collapse ? 'collapse' : 'expand'" class="sidebar-logo-link" to="/" :aria-label="title">
        <span class="sidebar-title" :class="{ 'sidebar-title--mark': collapse }" :title="title">
          {{ collapse ? title.charAt(0) : title }}
        </span>
      </router-link>
    </transition>
  </div>
</template>

<script setup lang="ts">
import settings from '@/settings'

defineOptions({ name: 'SidebarLogo' })
defineProps<{ collapse: boolean }>()

const { title } = settings
</script>

<style lang="scss" scoped>
.sidebarLogoFade-enter-active,
.sidebarLogoFade-leave-active {
  transition: opacity 0.28s ease;
}

.sidebarLogoFade-enter-from,
.sidebarLogoFade-leave-to {
  opacity: 0;
}

.sidebar-logo-container {
  position: relative;
  width: 100%;
  // Shared with the navbar, so the rule under this block and the one under it
  // land on the same line -- see --ga-header-h.
  height: var(--ga-header-h);
  line-height: var(--ga-header-h);
  // Part of the rail, not a plaque laid on top of it. This was a brand-colour
  // gradient, which put the most saturated block in the interface against the
  // darkest one and read as a patch rather than a header -- and on a light rail
  // it would have been the only saturated thing on screen.
  background: var(--rail-bg);
  border-bottom: 1px solid var(--rail-border);
  text-align: center;
  overflow: hidden;

  & .sidebar-logo-link {
    // 绝对定位使折叠/展开两个链接在过渡期重叠而非互相挤压，
    // 否则同时存在时后者会被推出容器，造成 logo 错位、被裁切
    position: absolute;
    top: 0;
    left: 0;
    height: 100%;
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    text-decoration: none;
    padding: 0 21px;
    box-sizing: border-box;

    & .sidebar-title {
      display: inline-block;
      color: var(--rail-title);
      font-weight: 700;
      font-size: 20px;
      letter-spacing: .02em;
      line-height: 1.25;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    // 折叠态的单字标记：放大字号补偿信息量的缺失
    & .sidebar-title--mark {
      font-size: 22px;
      letter-spacing: 0;
    }
  }

  &.is-collapsed .sidebar-logo-link {
    padding: 0 6px;
  }
}
</style>
