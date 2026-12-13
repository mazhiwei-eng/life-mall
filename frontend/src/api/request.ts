import axios, { AxiosError, type AxiosRequestConfig, type InternalAxiosRequestConfig } from 'axios'
import { ElMessage } from 'element-plus'

import type { ApiResponse } from '@/types/api'
import { AuthSession, sameSession, SessionChangedError } from './auth-session'

/** Token 持久化 key：使用 localStorage，保证 PC 新标签页打开不掉登录 */
export const TOKEN_STORAGE_KEY = 'lifemall_token'

export function getToken(): string {
  return localStorage.getItem(TOKEN_STORAGE_KEY) || ''
}

export function setToken(token: string): void {
  session.setToken(token)
}

export function clearToken(): void {
  if (getToken()) session.setToken('')
}

let tokenUpdatedHandler: ((token: string) => void) | null = null
export function setTokenUpdatedHandler(handler: (token: string) => void): void { tokenUpdatedHandler = handler }

function persistToken(token: string): void {
  const previous = getToken()
  if (token) localStorage.setItem(TOKEN_STORAGE_KEY, token)
  else localStorage.removeItem(TOKEN_STORAGE_KEY)
  if (previous !== token) tokenUpdatedHandler?.(token)
}

type UnauthorizedHandler = () => void

let unauthorizedHandler: UnauthorizedHandler | null = null

/** 由 main.ts 注册 401 统一处理逻辑（避免 request 层直接依赖 store / router 造成循环依赖） */
export function setUnauthorizedHandler(handler: UnauthorizedHandler | null): void {
  unauthorizedHandler = handler
}

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '/api'

// Use a separate client so a failed refresh cannot enter the 401 interceptor again.
export const refreshClient = axios.create({
  baseURL: API_BASE_URL, timeout: 10000, withCredentials: true,
  headers: { 'X-Requested-With': 'XMLHttpRequest' },
})

let credentialQueue: Promise<unknown> = Promise.resolve()
function credentialLock<T>(action: () => Promise<T>): Promise<T> {
  const run = () => typeof navigator !== 'undefined' && navigator.locks
    ? navigator.locks.request('lifemall-auth-session', action) : action()
  const result = credentialQueue.then(run, run)
  credentialQueue = result.catch(() => undefined)
  return result
}

const session = new AuthSession({
  read: getToken, write: persistToken, lock: credentialLock,
  unauthorized: () => unauthorizedHandler?.(),
  refresh: async () => {
    const response = await refreshClient.post<ApiResponse<{ token: string }>>('/user/refresh')
    if (!response.data.success || !response.data.data?.token) throw new Error('登录刷新失败')
    return response.data.data
  },
})

window.addEventListener('storage', (event) => {
  if (event.key === TOKEN_STORAGE_KEY || event.key === null) {
    session.changedElsewhere(event.oldValue || '', getToken())
    tokenUpdatedHandler?.(getToken())
  }
})

function credentialPath(url = ''): boolean {
  return /^\/user\/(login|demo-login|logout|refresh)$/.test(url)
}

type AuthRequestConfig = InternalAxiosRequestConfig & { _authRetried?: boolean; _authToken?: string; _authRevision?: number }

const service = axios.create({
  baseURL: API_BASE_URL,
  timeout: 10000,
  withCredentials: true,
  headers: { 'X-Requested-With': 'XMLHttpRequest' },
})

service.interceptors.request.use(async (config: AuthRequestConfig) => {
  if (config._authRetried && (config._authRevision !== session.version || !sameSession(config._authToken || '', getToken()))) throw new SessionChangedError()
  const token = credentialPath(config.url) || config._authRetried ? getToken() : await session.tokenForRequest()
  config._authRevision = session.version
  config._authToken = token
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  } else {
    delete config.headers.Authorization
  }
  return config
})

service.interceptors.response.use(
  (response) => {
    const payload = response.data as ApiResponse<unknown>
    if (payload && payload.success === false) {
      const message = payload.errorMsg || '操作失败'
      ElMessage.error(message)
      return Promise.reject(new Error(message))
    }
    return response
  },
  async (error: AxiosError<ApiResponse<unknown>>) => {
    if (error instanceof SessionChangedError) return Promise.reject(error)
    const status = error.response?.status
    const payload = error.response?.data
    let message = payload?.errorMsg || error.message || '网络异常，请稍后重试'

    if (status === 401) {
      const config = error.config as AuthRequestConfig | undefined
      if (config?._authRevision !== undefined && config._authRevision !== session.version) return Promise.reject(new SessionChangedError())
      if (config?._authToken && !sameSession(config._authToken, getToken())) return Promise.reject(new SessionChangedError())
      if (config && !credentialPath(config.url) && !config._authRetried && config._authToken) {
        config._authRetried = true
        try {
          await session.refresh(config._authToken)
        } catch (refreshError) {
          if (!(refreshError instanceof SessionChangedError) && (refreshError as AxiosError).response?.status !== 401) {
            ElMessage.error('登录刷新暂不可用，请稍后重试')
          }
          return Promise.reject(refreshError)
        }
        return service.request(config)
      }
      if (!credentialPath(config?.url)) {
        // A late response from a previous login must not clear the new session.
        if (config?._authToken && config._authToken !== getToken()) return Promise.reject(new SessionChangedError())
        session.expire()
      }
      // 401 由全局登录引导接管，这里不再弹错误提示
      return Promise.reject(new Error('请先登录'))
    }
    if (status === 429) {
      message = '操作太频繁了，请稍后再试'
    }
    if (!error.response) {
      message = '网络连接失败，请检查网络或后端服务是否已启动'
    }
    ElMessage.error(message)
    return Promise.reject(new Error(message))
  },
)

export interface UnwrappedResult<T> {
  data: T
  total?: number
}

async function request<T>(config: AxiosRequestConfig): Promise<UnwrappedResult<T>> {
  const run = async () => {
    const response = await service.request<ApiResponse<T>>(config)
    const payload = response.data
    return { data: payload?.data as T, total: payload?.total }
  }
  if (/^\/user\/(login|demo-login|logout)$/.test(config.url || '')) {
    return session.credentialRequest(config.url === '/user/logout' ? 'logout' : 'login', run,
      (result) => (result.data as { token: string }).token)
  }
  return run()
}

/** 统一请求封装：直接返回 { data, total }，泛型 T 为后端 data 字段类型 */
export const http = {
  get<T>(url: string, params?: Record<string, unknown>, config?: AxiosRequestConfig) {
    return request<T>({ ...config, url, method: 'GET', params })
  },
  post<T>(url: string, data?: unknown, config?: AxiosRequestConfig) {
    return request<T>({ ...config, url, method: 'POST', data })
  },
  put<T>(url: string, data?: unknown, config?: AxiosRequestConfig) {
    return request<T>({ ...config, url, method: 'PUT', data })
  },
  delete<T>(url: string, params?: Record<string, unknown>, config?: AxiosRequestConfig) {
    return request<T>({ ...config, url, method: 'DELETE', params })
  },
}

export default service
