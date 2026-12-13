/**
 * Domain types for the admin module.
 *
 * Fields are named as the Go side sends them. Most are optional because the
 * list endpoint returns a subset of what the detail endpoint does, and the same
 * type describes a row, a loaded record and a form being filled in.
 */

/** A user, as returned by /api/v1/sys-user. */
export interface SysUser {
  userId?: number
  username?: string
  nickName?: string
  password?: string
  phone?: string
  email?: string
  sex?: string
  /** '1' disabled, '2' enabled. A string, not a boolean -- the backend's choice. */
  status?: string
  avatar?: string
  remark?: string
  deptId?: number
  postId?: number
  roleId?: number
  dept?: { deptId?: number, deptName?: string }
  createdAt?: string
}

/** Filters the user list accepts, on top of the paging keys. */
export interface SysUserQuery {
  accountType?: 'admin'
  username?: string
  phone?: string
  status?: string
  /** Set by clicking the department tree, in the `/id/` path form the API wants. */
  deptId?: string
}

/**
 * A role. `dataScope`/`deptIds` describe the department-scope grant, whose
 * admin UI is gone; the backend still accepts the fields, so forms pass them
 * through untouched.
 */
export interface SysRole {
  userCount?: number
  roleId?: number
  roleName?: string
  roleKey?: string
  roleSort?: number
  dataScope?: string
  status?: string
  remark?: string
  menuIds?: number[]
  sysMenu?: SysMenu[] | null
  deptIds?: number[]
  createdAt?: string
}

export interface SysRoleQuery {
  roleName?: string
  roleKey?: string
  status?: string
}

/** Role grants used to count accessible pages. */
export interface SysMenu {
  menuId?: number
  menuName?: string
  parentId?: number
  menuType?: 'M' | 'C' | 'F'
  visible?: string
}
