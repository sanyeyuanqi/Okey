export default {
  title: 'Okey',

  /**
   * 是否显示顶部导航
   * 注：Element Plus 2.14.0 水平 el-menu 有 calcSliceIndex/childNodes bug，暂关闭
   */
  topNav: false,

  /**
   * @type {boolean} true | false
   * @description Whether need tagsView
   */
  tagsView: false,

  /**
   * @type {boolean} true | false
   * @description Whether fix the header
   */
  fixedHeader: true,

  /**
   * @type {boolean} true | false
   * @description Whether show the logo in sidebar
   */
  sidebarLogo: true,

  /**
   * @type {string | array} 'production' | ['production', 'development']
   * @description Need show err logs component.
   * The default is only used in the production env
   * If you want to also use it in dev, you can pass ['production', 'development']
   */
  errorLog: 'production',

  /**
   * Use a dark sidebar as the fixed layout style.
   */
  themeStyle: 'dark'

  /**
   * Light and dark are NOT set here.
   *
   * The colour scheme is seeded from localStorage by the store, because a
   * snippet in index.html has already painted the page from that same value
   * before any of this module loads -- a default here would only be able to
   * disagree with what is on screen. src/utils/color-scheme.ts owns it, and
   * its own default is 'system'.
   */
}
