import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AxiosError, AxiosHeaders, type InternalAxiosRequestConfig } from 'axios'

vi.mock('element-plus', () => ({ ElMessage: { error: vi.fn() } }))

function jwt(sid = 'session-a', expired = false) {
  return `header.${btoa(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + (expired ? -60 : 1800), sid, nonce: Math.random() }))}.signature`
}

function response(config: InternalAxiosRequestConfig, data: unknown = null) {
  return { data: { success: true, data }, status: 200, statusText: 'OK', headers: new AxiosHeaders(), config }
}

function denied(config: InternalAxiosRequestConfig, status = 401): never {
  throw new AxiosError('request failed', String(status), config, undefined, {
    ...response(config), status, data: { success: false, errorMsg: 'request failed' },
  })
}

beforeEach(() => {
  vi.resetModules()
  const values = new Map<string, string>()
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
    removeItem: (key: string) => values.delete(key),
  })
  vi.stubGlobal('window', { addEventListener: vi.fn() })
  vi.stubGlobal('navigator', { locks: { request: vi.fn((_name, action) => action()) } })
})

describe('HTTP automatic renewal', () => {
  it('refreshes once for parallel 401s and retries each original request once', async () => {
    const { default: service, refreshClient, http, setToken, getToken } = await import('../src/api/request')
    const old = jwt(), renewed = jwt()
    setToken(old)
    const refresh = vi.fn(async (config) => response(config, { token: renewed }))
    refreshClient.defaults.adapter = refresh
    const business = vi.fn(async (config) => {
      if (config.headers.Authorization === `Bearer ${old}`) denied(config)
      return response(config, 'ok')
    })
    service.defaults.adapter = business
    const results = await Promise.all(Array.from({ length: 8 }, () => http.post('/business/write', { value: 1 })))
    expect(results.every((result) => result.data === 'ok')).toBe(true)
    expect(refresh).toHaveBeenCalledTimes(1)
    expect(business).toHaveBeenCalledTimes(16)
    expect(getToken()).toBe(renewed)
  })

  it('renews an expired JWT before a public endpoint can silently return anonymous data', async () => {
    const { default: service, refreshClient, http, setToken } = await import('../src/api/request')
    const renewed = jwt()
    setToken(jwt('session-a', true))
    refreshClient.defaults.adapter = vi.fn(async (config) => response(config, { token: renewed }))
    service.defaults.adapter = vi.fn(async (config) => {
      expect(config.headers.Authorization).toBe(`Bearer ${renewed}`)
      return response(config, { liked: true })
    })
    expect((await http.get('/blog/42')).data).toEqual({ liked: true })
    expect(refreshClient.defaults.adapter).toHaveBeenCalledTimes(1)
    expect(service.defaults.adapter).toHaveBeenCalledTimes(1)
  })

  it('reuses the renewed token for a late 401 instead of rotating twice', async () => {
    const { default: service, refreshClient, http, setToken } = await import('../src/api/request')
    const old = jwt(), renewed = jwt()
    setToken(old)
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    refreshClient.defaults.adapter = vi.fn(async (config) => response(config, { token: renewed }))
    service.defaults.adapter = vi.fn(async (config) => {
      if (config.headers.Authorization === `Bearer ${old}`) {
        if (config.url === '/late') await gate
        denied(config)
      }
      return response(config, 'ok')
    })
    const late = http.get('/late')
    await http.get('/fast')
    release()
    await late
    expect(refreshClient.defaults.adapter).toHaveBeenCalledTimes(1)
  })

  it('stops after a single retry and clears the session once', async () => {
    const { default: service, refreshClient, http, setToken, getToken, setUnauthorizedHandler, setTokenUpdatedHandler, clearToken } = await import('../src/api/request')
    setToken(jwt())
    const unauthorized = vi.fn(() => clearToken())
    setUnauthorizedHandler(unauthorized)
    setTokenUpdatedHandler((token) => { if (!token) clearToken() })
    refreshClient.defaults.adapter = vi.fn(async (config) => response(config, { token: jwt() }))
    service.defaults.adapter = vi.fn(async (config) => denied(config))
    await expect(http.get('/private')).rejects.toThrow('请先登录')
    expect(service.defaults.adapter).toHaveBeenCalledTimes(2)
    expect(refreshClient.defaults.adapter).toHaveBeenCalledTimes(1)
    expect(unauthorized).toHaveBeenCalledTimes(1)
    expect(getToken()).toBe('')
  })

  it.each([401, 503])('handles refresh status %s without replaying the write', async (status) => {
    const { default: service, refreshClient, http, setToken, getToken, setUnauthorizedHandler } = await import('../src/api/request')
    const old = jwt()
    setToken(old)
    const unauthorized = vi.fn()
    setUnauthorizedHandler(unauthorized)
    refreshClient.defaults.adapter = vi.fn(async (config) => denied(config, status))
    service.defaults.adapter = vi.fn(async (config) => denied(config))
    await Promise.allSettled([http.put('/blog/like/42'), http.put('/blog/collect/42')])
    expect(refreshClient.defaults.adapter).toHaveBeenCalledTimes(1)
    expect(service.defaults.adapter).toHaveBeenCalledTimes(2)
    expect(getToken()).toBe(status === 401 ? '' : old)
    expect(unauthorized).toHaveBeenCalledTimes(status === 401 ? 1 : 0)
  })

  it('does not replay a network failure that might already have changed business state', async () => {
    const { default: service, refreshClient, http, setToken, getToken } = await import('../src/api/request')
    const old = jwt()
    setToken(old)
    refreshClient.defaults.adapter = vi.fn()
    service.defaults.adapter = vi.fn(async (config) => { throw new AxiosError('timeout', 'ECONNABORTED', config) })
    await expect(http.put('/blog/like/42')).rejects.toThrow()
    expect(service.defaults.adapter).toHaveBeenCalledTimes(1)
    expect(refreshClient.defaults.adapter).not.toHaveBeenCalled()
    expect(getToken()).toBe(old)
  })

  it('allows login with an expired access token and prevents an old 401 from replaying under a new account', async () => {
    const { default: service, refreshClient, http, setToken, getToken } = await import('../src/api/request')
    const old = jwt(), anotherAccount = jwt('session-b')
    setToken(old)
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    refreshClient.defaults.adapter = vi.fn()
    service.defaults.adapter = vi.fn(async (config) => {
      if (config.url === '/late-write') { await gate; denied(config) }
      return response(config, { token: anotherAccount })
    })
    const late = http.post('/late-write').catch((error) => error)
    await vi.waitFor(() => expect(service.defaults.adapter).toHaveBeenCalledTimes(1))
    setToken(jwt('session-a', true))
    await http.post('/user/login', {})
    release()
    expect((await late).message).toContain('登录状态已变化')
    expect(getToken()).toBe(anotherAccount)
    expect(refreshClient.defaults.adapter).not.toHaveBeenCalled()
    expect(service.defaults.adapter).toHaveBeenCalledTimes(2)
  })

  it('keeps the session when server-side logout fails', async () => {
    const { default: service, http, setToken, getToken } = await import('../src/api/request')
    const old = jwt()
    setToken(old)
    service.defaults.adapter = vi.fn(async (config) => denied(config, 503))
    await expect(http.post('/user/logout')).rejects.toThrow()
    expect(getToken()).toBe(old)
  })

  it('does not replay across accounts even before the other tab storage event is delivered', async () => {
    const { default: service, refreshClient, http, setToken, getToken, TOKEN_STORAGE_KEY } = await import('../src/api/request')
    setToken(jwt())
    const anotherAccount = jwt('session-b')
    service.defaults.adapter = vi.fn(async (config) => {
      localStorage.setItem(TOKEN_STORAGE_KEY, anotherAccount)
      denied(config)
    })
    refreshClient.defaults.adapter = vi.fn()
    await expect(http.post('/business/write')).rejects.toThrow('登录状态已变化')
    expect(getToken()).toBe(anotherAccount)
    expect(service.defaults.adapter).toHaveBeenCalledTimes(1)
    expect(refreshClient.defaults.adapter).not.toHaveBeenCalled()
  })
})
