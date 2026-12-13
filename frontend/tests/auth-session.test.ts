import { describe, expect, it, vi } from 'vitest'
import { AuthSession, expiresSoon, SessionChangedError } from '../src/api/auth-session'

function jwt(exp: number, sid = 'session-a') {
  return `header.${btoa(JSON.stringify({ exp, sid }))}.signature`
}

describe('refresh coordination', () => {
  it('shares an in-flight refresh and reuses a token already replaced in another tab', async () => {
    const old = jwt(1), renewed = jwt(2)
    let stored = old
    let queue: Promise<unknown> = Promise.resolve()
    const lock = <T>(action: () => Promise<T>) => {
      const next = queue.then(action)
      queue = next.catch(() => undefined)
      return next
    }
    const refresh = vi.fn(async () => ({ token: renewed }))
    const options = { read: () => stored, write: (token: string) => { stored = token }, refresh, lock, unauthorized: vi.fn() }
    const tab1 = new AuthSession(options)
    const tab2 = new AuthSession(options)
    await expect(Promise.all([tab1.refresh(old), tab1.refresh(old), tab2.refresh(old)])).resolves.toEqual([renewed, renewed, renewed])
    expect(refresh).toHaveBeenCalledTimes(1)
  })

  it('treats an expired token as a renewal trigger, and distinguishes session changes', () => {
    const now = Date.now()
    expect(expiresSoon(jwt(Math.floor(now / 1000) - 1), now)).toBe(true)
    expect(expiresSoon(jwt(Math.floor(now / 1000) + 60), now)).toBe(false)
    expect(expiresSoon('old-uuid', now)).toBe(true)
    const session = new AuthSession({ read: () => '', write: vi.fn(), refresh: vi.fn(), lock: (action) => action(), unauthorized: vi.fn() })
    session.changedElsewhere(jwt(1), jwt(2))
    expect(session.version).toBe(0)
    session.changedElsewhere(jwt(2), jwt(3, 'another-login'))
    expect(session.version).toBe(1)
  })

  it('does not restore a logged-out session from a late refresh response', async () => {
    let stored = 'old'
    let resolve!: (value: { token: string }) => void
    const refresh = vi.fn(() => new Promise<{ token: string }>((done) => { resolve = done }))
    let queue: Promise<unknown> = Promise.resolve()
    const session = new AuthSession({
      read: () => stored, write: (token) => { stored = token }, refresh, unauthorized: vi.fn(),
      lock: (action) => { const next = queue.then(action); queue = next.catch(() => undefined); return next },
    })
    const pending = session.refresh('old').catch((error) => error)
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1))
    const logoutAction = vi.fn(async () => ({}))
    const logout = session.credentialRequest('logout', logoutAction, () => '')
    expect(logoutAction).not.toHaveBeenCalled()
    resolve({ token: 'late' })
    expect(await pending).toBeInstanceOf(SessionChangedError)
    await logout
    expect(stored).toBe('')
    expect(logoutAction).toHaveBeenCalledTimes(1)
  })
})
