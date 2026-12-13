import Cookies from 'js-cookie'

const TokenKey = 'Admin-Token'
const sessionSeconds = 24 * 60 * 60

// JWT times are Unix seconds. The server validates the signed claims; the
// browser only uses them to stop displaying an expired session.
export function tokenDeadline(token) {
  if (!token) return undefined
  try {
    const payload = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    const { exp, orig_iat: issued } = JSON.parse(atob(payload))
    if (!Number.isSafeInteger(exp)) return undefined
    return 1000 * (Number.isSafeInteger(issued) ? Math.min(exp, issued + sessionSeconds) : exp)
  } catch {
    return undefined
  }
}

export function getToken() {
  const token = Cookies.get(TokenKey)
  const deadline = tokenDeadline(token)
  return deadline !== undefined && deadline <= Date.now() ? undefined : token
}

export function setToken(token) {
  // SameSite strict: the SPA is same-origin with the API (nginx proxies /api),
  // so no cross-site senders; Secure stays off for the plain-HTTP intranet.
  const deadline = tokenDeadline(token)
  return Cookies.set(TokenKey, token, { sameSite: 'strict', ...(deadline !== undefined && { expires: new Date(deadline) }) })
}

export function removeToken() {
  return Cookies.remove(TokenKey)
}
