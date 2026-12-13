/**
 * Menu titles, keyed by `sys_menu.menu_name`.
 *
 * Generated against config/db.sql: every visible menu (menu_type M or C -- the
 * button rows are permission points and never render) has a non-empty, unique
 * menu_name, which is what makes it usable as a key. Buttons are absent on
 * purpose.
 *
 * A menu the user created themselves has no entry here, and that is a normal
 * state, not a gap: lang/backend.ts falls back to the database title. Adding a
 * language means adding a file like this one -- no schema change, no backend
 * change.
 *
 * The comment on each line is the Chinese the database actually stores, so a
 * reviewer can check a translation without opening the SQL.
 */
export default {
  Admin: 'System', // 系统管理
  NaSubAdmin: 'Overview and Accounts',
  NaSubPortalAccountDir: 'Overview and Accounts',
  NaSubAdminChannelDir: 'Channels',
  NaSubPortal: 'Channels',
  NaSubAdminOpsDir: 'Configuration and Operations',
  NaSubAdminChannels: 'Channel Management',
  NaSubPortalChannels: 'My Channels',
  NaSubPortalSubs: 'Subaccount Management',
  NaSubAdminProxyPool: 'Proxy Pool',
  NaSubAdminLostChannels: 'Lost Channels',
  NaSubAdminAuditLogs: 'Audit Log',
  SysUserManage: 'Accounts', // 账户管理
  SysAdminAccounts: 'Administrators', // 管理员
  NaSubAdminSubAccounts: 'Subaccount Management', // 子账户管理
  NaSubUsers: 'Supplier Management', // 供应商管理
  NaSubModelQuotes: 'Model Quotes', // 模型折扣
  SysRoleManage: 'Role Permissions', // 角色权限
  NaSubPools: 'New API Instances', // New API 实例
  NaSubTypeModels: 'Model Configuration', // 模型配置
  NaSubAdminKeys: 'Key Management', // 密钥管理
  NaSubAdminUpload: 'Upload Keys' // 上传密钥
}
