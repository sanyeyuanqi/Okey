<template>
  <div class="navbar">
    <hamburger id="hamburger-container" :is-active="sidebar.opened" :aria-label="$t('layout.sidebar.navigation')" class="hamburger-container" @toggle-click="toggleSideBar" />

    <breadcrumb v-if="!topNav" id="breadcrumb-container" class="breadcrumb-container" />
    <top-nav v-if="topNav" id="topmenu-container" class="breadcrumb-container" />

    <div class="right-menu">
      <div class="navbar-tools">
        <button
          type="button"
          class="theme-switch"
          role="switch"
          :aria-label="$t('layout.blackTheme')"
          :aria-checked="isDarkTheme"
          :title="$t('layout.switchTheme')"
          @click="toggleColorScheme"
        >
          <span class="theme-switch__track" aria-hidden="true">
            <span class="theme-switch__thumb">
              <i :class="isDarkTheme ? 'ri-moon-line' : 'ri-sun-line'" />
            </span>
          </span>
        </button>
        <div v-if="device!=='mobile'" class="right-menu-item navbar-theme-picker">
          <theme-picker
            id="theme-color"
            :title="$t('layout.themeColor')"
            :aria-label="$t('layout.themeColor')"
            @change="themeChange"
          />
        </div>
        <lang-select id="lang-select" class="right-menu-item" />
      </div>

      <el-dropdown
        class="avatar-container"
        trigger="click"
        placement="bottom-end"
        popper-class="account-menu-popper"
        :show-arrow="false"
        @command="handleAccountCommand"
      >
        <button type="button" class="avatar-wrapper" :aria-label="$t('layout.accountMenu')">
          <user-avatar :size="28" class="user-avatar" />
          <span v-if="device !== 'mobile'" class="account-identity">
            <span class="account-name" :title="name">{{ name }}</span>
            <span v-if="accountRole" class="account-role" :title="$t(accountRole)">{{ $t(accountRole) }}</span>
          </span>
          <i class="ri-arrow-down-s-line" aria-hidden="true" />
        </button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="password">
              <i class="ri-lock-line" aria-hidden="true" />
              {{ $t('profile.password.title') }}
            </el-dropdown-item>
            <el-dropdown-item command="logout" divided class="account-logout">
              <i class="ri-logout-box-r-line" aria-hidden="true" />
              {{ $t('layout.logout') }}
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </div>
    <change-password-dialog v-model="changePasswordOpen" />
  </div>
</template>

<script>
import { mapState } from 'pinia'
import { useSettingsStore } from '@/stores/settings'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import { isDarkScheme } from '@/utils/color-scheme'
import Breadcrumb from '@/components/Breadcrumb'
import TopNav from '@/components/TopNav'
import Hamburger from '@/components/Hamburger'
import ThemePicker from '@/components/ThemePicker'
import LangSelect from '@/components/LangSelect'
import UserAvatar from '@/components/UserAvatar.vue'
import ChangePasswordDialog from '@/components/accounts/ChangePasswordDialog.vue'

const accountRoleKeys = {
  admin: 'layout.accountRoles.admin',
  ops: 'layout.accountRoles.ops',
  nasub_portal: 'layout.accountRoles.supplier',
  nasub_portal_sub: 'layout.accountRoles.subAccount'
}

export default {
  components: {
    Breadcrumb,
    TopNav,
    Hamburger,
    ThemePicker,
    LangSelect,
    UserAvatar,
    ChangePasswordDialog
  },
  data: () => ({ changePasswordOpen: false }),
  computed: {
    ...mapState(useAppStore, ['sidebar', 'device']),
    ...mapState(useSettingsStore, ['topNav']),
    ...mapState(useUserStore, ['name', 'roles']),
    isDarkTheme() {
      return isDarkScheme.value
    },
    accountRole() {
      return accountRoleKeys[this.roles[0]]
    }
  },
  methods: {
    handleAccountCommand(command) {
      if (command === 'password') this.changePasswordOpen = true
      if (command === 'logout') void this.logout()
    },
    themeChange(value) {
      useSettingsStore().changeSetting({ key: 'theme', value })
    },
    toggleColorScheme() {
      useSettingsStore().changeSetting({ key: 'colorScheme', value: this.isDarkTheme ? 'light' : 'dark' })
    },
    toggleSideBar() {
      useAppStore().toggleSideBar()
    },
    async logout() {
      try {
        await this.$confirm(this.$t('layout.logoutConfirm'), this.$t('common.notice'), {
          confirmButtonText: this.$t('common.confirm'),
          cancelButtonText: this.$t('common.cancel'),
          type: 'warning'
        })
      } catch {
        return
      }
      await useUserStore().LogOut()
      // Navigate before reloading so the guard does not retain the old page.
      const reload = () => location.reload()
      this.$router.replace('/login').then(reload, reload)
    }
  }
}
</script>

<style lang="scss" scoped>
.navbar {
  --navbar-control-size: 32px;
  display: flex;
  align-items: center;
  gap: 14px;
  box-sizing: border-box;
  height: var(--ga-header-h);
  padding-inline: 14px;
  overflow: hidden;
  position: relative;
  background: var(--ga-bg-container);
  border-bottom: 1px solid var(--ga-border-light);

  .hamburger-container {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 var(--navbar-control-size);
    height: var(--navbar-control-size);
    padding: 0;
    border: 1px solid var(--ga-border-light);
    border-radius: var(--ga-radius-lg);
    background: var(--ga-bg-subtle);
    line-height: 1;
    cursor: pointer;
    transition: background .2s, color .2s;
    -webkit-tap-highlight-color: transparent;
    color: var(--ga-text-2);

    :deep(.hamburger) {
      width: 17px;
      height: 17px;
      fill: currentColor;
    }

    &:hover {
      background: var(--ga-bg-hover);
      color: var(--ga-text-1);
    }

    &:focus-visible {
      outline: 2px solid var(--el-color-primary);
      outline-offset: 2px;
    }
  }

  .breadcrumb-container {
    display: flex;
    align-items: center;
    flex: 1;
    min-width: 0;
    margin-left: 0;
    overflow: hidden;
    white-space: nowrap;
  }

  .right-menu {
    display: flex;
    align-items: center;
    gap: 10px;
    flex: 0 0 auto;
    margin-inline-start: auto;
    height: 100%;
    line-height: 1;

    .navbar-tools {
      display: flex;
      align-items: center;
      gap: 2px;
      padding: 2px;
      border: 1px solid var(--ga-border-light);
      border-radius: var(--ga-radius-lg);
      background: var(--ga-bg-subtle);
    }

    .theme-switch {
      display: inline-flex;
      flex-shrink: 0;
      align-items: center;
      justify-content: center;
      width: 46px;
      height: var(--navbar-control-size);
      padding: 0;
      border: 0;
      border-radius: var(--ga-radius);
      background: transparent;
      cursor: pointer;

      &:focus-visible {
        outline: 2px solid var(--el-color-primary);
        outline-offset: -2px;
      }

      &:hover {
        background: var(--ga-bg-hover);
      }

      &[aria-checked='true'] .theme-switch__track {
        border-color: var(--ga-brand);
        background: var(--ga-brand);
      }

      &[aria-checked='true'] .theme-switch__thumb {
        transform: translateX(18px);
      }
    }

    .theme-switch__track {
      display: flex;
      align-items: center;
      box-sizing: border-box;
      width: 40px;
      height: 22px;
      padding: 2px;
      border: 1px solid var(--ga-border);
      border-radius: 12px;
      background: var(--ga-bg-subtle);
    }

    .theme-switch__thumb {
      display: grid;
      width: 16px;
      height: 16px;
      place-items: center;
      border-radius: 50%;
      background: #fff;
      box-shadow: 0 1px 2px rgb(0 0 0 / 20%);
      color: #262626;
      font-size: 12px;
    }

    .right-menu-item {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      flex-shrink: 0;
      box-sizing: border-box;
      width: var(--navbar-control-size);
      height: var(--navbar-control-size);
      padding: 0;
      border-radius: var(--ga-radius);
      color: var(--ga-text-2);
      transition: background .2s, color .2s;

      &:hover,
      &:focus-within {
        background: var(--ga-bg-hover);
        color: var(--ga-text-1);
      }

      :deep(.theme-picker-trigger),
      :deep(.lang-select) {
        font-size: 17px;
      }
    }

    .avatar-container {
      display: flex;
      align-items: center;
      flex-shrink: 0;
      height: var(--navbar-control-size);
      padding-inline-start: 9px;
      border-inline-start: 1px solid var(--ga-border-light);

      .avatar-wrapper {
        display: flex;
        align-items: center;
        gap: 7px;
        box-sizing: border-box;
        height: 38px;
        padding: 0 4px;
        border: 0;
        border-radius: var(--ga-radius-lg);
        background: transparent;
        color: var(--ga-text-2);
        cursor: pointer;
        transition: background .2s;

        &:hover,
        &:focus-visible {
          background: var(--ga-bg-hover);
        }

        &:focus-visible {
          outline: 2px solid var(--el-color-primary);
          outline-offset: 1px;
        }

        .user-avatar {
          border: 0;
          box-shadow: none;
        }

        .account-identity {
          display: grid;
          gap: 2px;
          max-inline-size: min(24vw, 18rem);
          text-align: start;
        }

        .account-name,
        .account-role {
          overflow: hidden;
          text-overflow: ellipsis;
          white-space: nowrap;
          line-height: 1.15;
        }

        .account-name {
          color: var(--ga-text-1);
          font-size: 13px;
          font-weight: 600;
        }

        .account-role {
          color: var(--ga-text-2);
          font-size: 11px;
        }

        > .ri-arrow-down-s-line {
          flex-shrink: 0;
          font-size: 12px;
          color: var(--ga-text-3);
        }
      }
    }
  }

  @media (max-width: 767px) {
    gap: 8px;
    padding-inline: 9px;

    .right-menu {
      gap: 6px;

      .avatar-container {
        padding-inline-start: 6px;
      }
    }
  }
}

:global(.account-menu-popper .el-dropdown-menu) {
  min-width: 132px;
}

:global(.account-menu-popper .account-logout) {
  color: var(--el-color-danger);
}
</style>
