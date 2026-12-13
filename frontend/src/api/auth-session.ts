export class SessionChangedError extends Error {
  constructor() { super('登录状态已变化，请重试') }
}

interface SessionOptions {
  read: () => string
  write: (token: string) => void
  refresh: () => Promise<{ token: string }>
  lock: <T>(action: () => Promise<T>) => Promise<T>
  unauthorized: () => void
}

/** Coordinates rotation, late 401s and credential changes without replaying business writes. */
export class AuthSession {
  private pending: Promise<string> | null = null
  private revision = 0
  private closing = false
  private expired = false

  constructor(private readonly options: SessionOptions) {}

  get version(): number { return this.revision }

  setToken(token: string): void {
    this.revision++
    this.expired = false
    this.options.write(token)
  }

  changedElsewhere(previous: string, current: string): void {
    if (!previous || !current || sessionID(previous) !== sessionID(current)) this.revision++
    this.expired = false
  }

  expire(): void {
    if (this.expired) return
    this.revision++
    this.expired = true
    this.options.write('')
    this.options.unauthorized()
  }

  async tokenForRequest(): Promise<string> {
    if (this.closing) throw new SessionChangedError()
    const token = this.options.read()
    if (token && expiresSoon(token)) return this.refresh(token)
    return token
  }

  refresh(observedToken: string): Promise<string> {
    if (this.closing) return Promise.reject(new SessionChangedError())
    if (this.pending) return this.pending
    const revision = this.revision
    const action = this.options.lock(async () => {
      if (this.closing) throw new SessionChangedError()
      const current = this.options.read()
      // Another tab/request already refreshed. Never consume its cookie again.
      if (current !== observedToken) {
        if (!sameSession(current, observedToken)) throw new SessionChangedError()
        return current
      }
      if (revision !== this.revision) throw new SessionChangedError()
      try {
        const data = await this.options.refresh()
        if (this.closing || revision !== this.revision || this.options.read() !== current) throw new SessionChangedError()
        if (!data.token) throw new Error('刷新接口未返回访问令牌')
        this.expired = false
        this.options.write(data.token)
        return data.token
      } catch (error) {
        if (revision === this.revision && !this.closing && statusOf(error) === 401) this.expire()
        throw error
      }
    })
    const pending = action.finally(() => { if (this.pending === pending) this.pending = null })
    this.pending = pending
    return pending
  }

  /** Login/logout share the refresh lock because all three replace the same cookie. */
  async credentialRequest<T>(kind: 'login' | 'logout', action: () => Promise<T>, token: (data: T) => string): Promise<T> {
    this.revision++
    if (kind === 'logout') this.closing = true
    try {
      return await this.options.lock(async () => {
        const data = await action()
        this.setToken(kind === 'logout' ? '' : token(data))
        return data
      })
    } finally {
      if (kind === 'logout') this.closing = false
    }
  }
}

export function statusOf(error: unknown): number | undefined {
  return (error as { response?: { status?: number } })?.response?.status
}

// Decoding only schedules renewal. All authorization decisions stay on the server.
export function expiresSoon(token: string, now = Date.now()): boolean {
  try {
    const encoded = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    const { exp } = JSON.parse(atob(encoded)) as { exp?: number }
    return typeof exp !== 'number' || exp * 1000 <= now + 5000
  } catch { return true }
}

function sessionID(token: string): string {
  try {
    const data = JSON.parse(atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')))
    return data.sid || token
  } catch { return token }
}

export function sameSession(previous: string, current: string): boolean {
  return Boolean(previous && current && sessionID(previous) === sessionID(current))
}
