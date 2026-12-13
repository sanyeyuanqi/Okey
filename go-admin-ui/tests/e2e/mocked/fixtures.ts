import { Page, BrowserContext } from '@playwright/test'
import { mockCrud, json } from './support/crud'

/**
 * Fixtures for the mock-driven e2e suite.
 *
 * The pre-existing specs under tests/e2e require a live Go backend plus a
 * hand-obtained JWT, which means they cannot run unattended and never guarded
 * anything in CI. These fixtures stub the API at the network layer instead, so
 * the suite exercises the real router, the real dynamic-route generation and
 * the real keep-alive wiring while depending on nothing outside the repo.
 *
 * What is verified here is front-end behaviour under a known-good API contract
 * -- exactly what the Composition API / Pinia migration is at risk of breaking.
 */

export const ADMIN_TOKEN = 'e2e-fake-token'

/** Shape returned by GET /api/v1/getinfo */
export const userInfo = {
  code: 200,
  data: {
    roles: ['admin'],
    name: 'e2e-admin',
    avatar: 'http://localhost/avatar.png',
    introduction: 'end to end test user',
    permissions: [
      'admin:sysUser:add',
      'admin:sysUser:edit',
      'admin:sysUser:remove',
      'admin:sysUser:resetPassword',
      'admin:sysRole:add',
      'admin:sysRole:edit',
      'admin:sysRole:update',
      'nasub:subs:manage'
    ]
  }
}

/**
 * Shape returned by GET /api/v1/menurole.
 *
 * `visible: '0'` means shown -- the flag is inverted and compared loosely in
 * generaMenu, so anything else hides the entry.
 */
export const menuTree = {
  code: 200,
  data: [
    {
      path: '/admin',
      component: 'Layout',
      visible: '0',
      menuName: 'AdminRoot',
      title: 'Admin',
      icon: 'star',
      noCache: false,
      children: [
        {
          path: 'sys-user',
          component: '/admin/sys-user/index',
          visible: '0',
          menuName: 'SysUserManage',
          title: 'User',
          icon: 'star',
          noCache: false,
          children: null
        },
        {
          path: 'sys-role',
          component: '/admin/sys-role/index',
          visible: '0',
          menuName: 'SysRoleManage',
          title: 'Role',
          icon: 'star',
          noCache: false,
          children: null
        },
        {
          // Same component under a menuName it does not answer to: the
          // keep-alive name-override probe below navigates here.
          path: 'renamed-role',
          component: '/admin/sys-role/index',
          visible: '0',
          menuName: 'RenamedInAdminUi',
          title: 'Renamed',
          icon: 'star',
          noCache: false,
          children: null
        },
        {
          path: '/portal/subs',
          component: '/nasub/portal/subs/index',
          visible: '0',
          menuName: 'NaSubPortalSubs',
          title: '子账户管理',
          icon: 'star',
          noCache: false,
          children: null
        },
        {
          path: '/nasub/admin/auditlogs',
          component: '/nasub/admin/auditlogs/index',
          visible: '0',
          menuName: 'NaSubAdminAuditLogs',
          title: '操作日志',
          icon: 'star',
          noCache: false,
          children: null
        }
      ]
    },
    {
      // 失联渠道页（真实部署挂在 /nasub 目录下，菜单 9536
      // NaSubAdminLostChannels）。这里给 e2e 一个独立根，避免与既有菜单
      // 断言耦合；lost-channels.spec 用它驱动动态路由。
      path: '/nasub',
      component: 'Layout',
      visible: '0',
      menuName: 'NasubAdminRoot',
      title: 'NaSub',
      icon: 'star',
      noCache: false,
      children: [
        {
          path: 'admin/lost-channels',
          component: '/nasub/admin/lost-channels/index',
          visible: '0',
          menuName: 'NaSubAdminLostChannels',
          title: '失联渠道',
          icon: 'link',
          noCache: false,
          children: null
        }
      ]
    }
  ]
}

/** Rows served by GET /api/v1/sys-user */
export const userRows = [
  {
    userId: 1,
    roleId: 1,
    username: 'admin',
    nickName: '超级管理员',
    phone: '13800000001',
    email: 'admin@example.com',
    sex: '0',
    status: '2',
    deptId: 1,
    dept: { deptId: 1, deptName: '研发部' },
    createdAt: '2026-08-01T10:00:00Z'
  },
  {
    userId: 2,
    roleId: 2,
    username: 'tester',
    nickName: '测试员',
    phone: '13800000002',
    email: 'tester@example.com',
    sex: '1',
    status: '1',
    deptId: 2,
    dept: { deptId: 2, deptName: '测试部' },
    createdAt: '2026-08-02T10:00:00Z'
  }
]

/** Rows served by GET /api/v1/role */
export const roleRows = [
  {
    roleId: 1,
    roleName: '超级管理员',
    roleKey: 'admin',
    roleSort: 1,
    dataScope: '1',
    status: '2',
    remark: '',
    menuIds: [1, 2],
    userCount: 1,
    createdAt: '2026-08-01T10:00:00Z'
  },
  {
    roleId: 2,
    roleName: '运营管理员',
    roleKey: 'ops',
    roleSort: 2,
    dataScope: '5',
    status: '2',
    remark: '',
    menuIds: [1],
    userCount: 1,
    createdAt: '2026-08-02T10:00:00Z'
  },
  {
    roleId: 3,
    roleName: '供应商',
    roleKey: 'nasub_portal',
    roleSort: 3,
    dataScope: '5',
    status: '2',
    remark: '',
    menuIds: [2],
    userCount: 2,
    createdAt: '2026-08-03T10:00:00Z'
  },
  {
    roleId: 4,
    roleName: '子账户',
    roleKey: 'nasub_portal_sub',
    roleSort: 4,
    dataScope: '5',
    status: '2',
    remark: '',
    menuIds: [],
    userCount: 2,
    createdAt: '2026-08-04T10:00:00Z'
  }
]

/** Injects the auth cookie so the router guard treats the session as signed in. */
export async function authenticate(context: BrowserContext) {
  await context.addCookies([{
    name: 'Admin-Token',
    value: ADMIN_TOKEN,
    domain: 'localhost',
    path: '/',
    httpOnly: false,
    secure: false,
    sameSite: 'Lax'
  }])
}

/**
 * Stubs every backend call the app shell makes, plus one mock per resource.
 *
 * Resources are composed from mockCrud rather than written out here, so adding a
 * page means adding a line and its rows, not another block of routes whose glob
 * has to be checked against every earlier one.
 *
 * The counters are grouped by resource -- `calls.role.list`, not
 * `calls.roleList`. Endpoints that are not CRUD (the password reset) keep their
 * own entries under `calls.extra`.
 */
/**
 * The three routes every signed-in page needs, shared by both mock sets.
 *
 * The catch-all must be registered before anything else: Playwright matches
 * routes in reverse registration order, so a catch-all added later would
 * swallow every request. Callers layer their specific routes on top of this.
 *
 * Counters live on the caller's object so each spec can assert how many times
 * the profile was fetched -- the sign-in tests care about that as much as the
 * authenticated ones do.
 */
async function installSessionMocks(page: Page, counters: { getinfo: number, menurole: number }) {
  // Settings and other incidental lookups are answered with an empty payload
  // so nothing waits on the network.
  await page.route('**/api/v1/**', async route => {
    await route.fulfill(json({ code: 200, data: {}}))
  })

  await page.route('**/api/v1/getinfo*', async route => {
    counters.getinfo++
    await route.fulfill(json(userInfo))
  })

  await page.route('**/api/v1/menurole*', async route => {
    counters.menurole++
    await route.fulfill(json(menuTree))
  })
}

export async function installApiMocks(page: Page) {
  const extra = { getinfo: 0, menurole: 0, passwordReset: 0 }

  /** Milliseconds to hold a write open, so a test can submit again mid-flight. */
  const delays = { userWrite: 0, passwordReset: 0 }

  await installSessionMocks(page, extra)

  // The home page's platform board: one cached-package payload, mirrored on
  // the Go board.Package json tags (service/board/board.go) inside the
  // handler's { generated_at, unchanged, package } envelope. The page polls
  // with a version and gets the payload only when it changes, so tests that
  // count requests see exactly one fetch. The hour/day buckets are computed
  // relative to "now": the page clips the hourly series to the last-24h
  // window and the daily series to the selected range, so fixed timestamps
  // would age into an empty chart.
  await page.route('**/api/v1/nasub/board*', async route => {
    const nowSec = Math.floor(Date.now() / 1000)
    const generatedAt = Math.floor(nowSec / 60) * 60
    const hourNow = Math.floor(nowSec / 3_600) * 3_600
    const today = new Date()
    today.setHours(0, 0, 0, 0)
    const dayNow = Math.floor(today.getTime() / 1000)
    await route.fulfill(json({ code: 200, msg: 'ok', data: {
      generated_at: generatedAt,
      unchanged: false,
      package: {
        generated_at: generatedAt,
        window_hours: 48,
        sites: [
          {
            pool_id: 1, name: '主站', up: true, stale: false,
            requests: 345_600, tokens: 2_498_310_000, quota_usd: 131_743.48,
            rpm: 2_030, tpm: 679_000_000, online_accounts: 3_714,
            series: [
              { hour: hourNow - 3 * 3_600, model: 'claude-sonnet-4-5', count: 200, tokens: 900_000, quota_usd: 5_000.5 },
              { hour: hourNow - 3 * 3_600, model: 'gpt-5.1', count: 100, tokens: 400_000, quota_usd: 3_000.25 },
              { hour: hourNow - 3600, model: 'claude-sonnet-4-5', count: 20, tokens: 90_000, quota_usd: 500.5 }
            ],
            daily: [
              { hour: dayNow, model: 'claude-sonnet-4-5', count: 2_200, tokens: 9_900_000, quota_usd: 55_000.5 },
              { hour: dayNow, model: 'gpt-5.1', count: 1_100, tokens: 4_400_000, quota_usd: 33_000.25 },
              { hour: dayNow - 86_400, model: 'claude-sonnet-4-5', count: 220, tokens: 990_000, quota_usd: 5_500.5 }
            ]
          },
          {
            pool_id: 2, name: '备用站', up: false, stale: true,
            requests: 0, tokens: 0, quota_usd: 0, rpm: 0, tpm: 0,
            online_accounts: 0, series: [], daily: []
          }
        ],
        totals: {
          requests: 345_600, tokens: 2_498_310_000, quota_usd: 131_743.48,
          rpm: 2_030, tpm: 679_000_000, online_accounts: 3_714
        }
      }
    }}))
  })

  await page.route('**/api/v1/roleMenuTreeselect/*', async route => {
    await route.fulfill(json({
      code: 200,
      data: {
        menus: [{ id: 1, label: '系统管理', children: [{ id: 2, label: '用户管理', children: [] }] }],
        checkedKeys: [2]
      }
    }))
  })

  await page.route('**/api/v1/role-status*', async route => {
    await route.fulfill(json({ code: 200, msg: 'ok' }))
  })

  await page.route('**/api/v1/user/pwd/reset*', async route => {
    extra.passwordReset++
    if (delays.passwordReset) {
      await new Promise(resolve => setTimeout(resolve, delays.passwordReset))
    }
    await route.fulfill(json({ code: 200, msg: 'ok' }))
  })

  const calls = {
    extra,
    user: await mockCrud(page, {
      base: 'sys-user',
      rows: userRows,
      idKey: 'userId',
      // The detail endpoint returns fields the list omits
      detail: row => ({ ...row, remark: '来自详情接口' }),
      delays: { write: delays.userWrite }
    }),
    role: await mockCrud(page, { base: 'role', rows: roleRows, idKey: 'roleId' }),
    auditLogs: await mockCrud(page, {
      base: 'nasub/auditlogs',
      rows: [{
        id: 1, actor_id: 1, actor_name: 'admin', action: 'channel.create',
        target: 'channel', target_id: '5', success: true, created_at: '2026-05-01T10:00:00Z',
        detail: {
          role: 'admin', ip: '192.0.2.10', http_method: 'POST',
          http_route: '/api/v1/nasub/channels', http_status: 201, query: 'region=west'
        }
      }],
      idKey: 'id'
    }),
    subs: await mockCrud(page, {
      base: 'nasub/portal/subs',
      rows: [{ userId: 10, username: 'test-sub', nickName: '测试子账户', madeAt: 1777629600, channels: 0 }],
      idKey: 'userId'
    })
  }

  return { calls, delays }
}

/** The answer installLoginMocks accepts; anything else is rejected. */
export const CAPTCHA_ANSWER = '1234'

/**
 * Mocks for the endpoints reachable *before* a session exists.
 *
 * Deliberately separate from installApiMocks, and used without authenticate():
 * every other spec starts by planting a cookie, which is precisely what makes
 * the sign-in path itself unreachable from them. The one page 91% of visitors
 * pass through was the one page nothing executed.
 *
 * The captcha is answered with a real 1x1 PNG data URI rather than a bare
 * string, because the page binds it to <img src> -- a placeholder would leave
 * the element broken and any assertion about it meaningless.
 */
export async function installLoginMocks(page: Page) {
  const calls = {
    captcha: 0,
    login: 0,
    getinfo: 0,
    menurole: 0,
    /** Body of the most recent sign-in attempt, as the client sent it. */
    lastLogin: null as Record<string, unknown> | null
  }

  await installSessionMocks(page, calls)

  await page.route('**/api/v1/app-config*', async route => {
    await route.fulfill(json({
      code: 200,
      data: { sys_app_name: 'AI 供应商系统', sys_app_logo: '' }
    }))
  })

  await page.route('**/api/v1/captcha*', async route => {
    calls.captcha++
    await route.fulfill(json({
      code: 200,
      // A distinct id per issue, so a test can prove the refresh actually
      // replaced the challenge instead of redrawing the same one.
      id: `e2e-captcha-${calls.captcha}`,
      data: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=='
    }))
  })

  await page.route('**/api/v1/login', async route => {
    calls.login++
    calls.lastLogin = JSON.parse(route.request().postData() || '{}')
    const { username, password, code } = calls.lastLogin as Record<string, string>

    if (username === 'admin' && password === '123456' && code === CAPTCHA_ANSWER) {
      await route.fulfill(json({ code: 200, token: ADMIN_TOKEN, data: null }))
      return
    }
    // 400, matching gin-jwt's LoginHandler: `mw.unauthorized(c, 400, ...)` for
    // every Authenticator failure, captcha included. Not 401 -- that code is
    // reserved for token validation and makes the interceptor reload the page,
    // which is a different path entirely.
    await route.fulfill(json({ code: 400, msg: '验证码错误', data: null }))
  })

  return calls
}
