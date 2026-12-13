import { describe, expect, it, vi } from 'vitest'
import { getToken, setToken } from '@/utils/auth'

const cookies = vi.hoisted(() => ({ get: vi.fn(), set: vi.fn() }))
vi.mock('js-cookie', () => ({ default: cookies }))

function jwt(exp: number, orig_iat: number) {
  return ['header', btoa(JSON.stringify({ exp, orig_iat })), 'signature'].join('.')
}

describe('login expiry', () => {
  const issued = 1800000000
  const deadline = issued + 86400

  it('persists a login through browser restarts until its precise expiry', () => {
    const token = jwt(deadline, issued)
    setToken(token)
    expect(cookies.set).toHaveBeenCalledWith('Admin-Token', token, { sameSite: 'strict', expires: new Date(deadline * 1000) })
  })

  it('retains the shorter expiry of a legacy token', () => {
    const token = jwt(issued + 7200, issued)
    setToken(token)
    expect(cookies.set).toHaveBeenLastCalledWith('Admin-Token', token, { sameSite: 'strict', expires: new Date((issued + 7200) * 1000) })
  })

  it('rejects a previously extended cookie exactly 24 hours from the first login', () => {
    const token = jwt(deadline + 3600, issued)
    cookies.get.mockReturnValue(token)
    const now = vi.spyOn(Date, 'now')
    try {
      now.mockReturnValue(deadline * 1000 - 1)
      expect(getToken()).toBe(token)
      now.mockReturnValue(deadline * 1000)
      expect(getToken()).toBeUndefined()
    } finally {
      now.mockRestore()
    }
  })
})
