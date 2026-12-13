import { http } from './request'
import type { DemoLoginReq, LoginReq, LoginRespData, SimpleUser, UserInfo } from '@/types/api'

/** 发送短信验证码（Query: phone） */
export async function sendCode(phone: string): Promise<void> {
  await http.post<null>('/user/code', undefined, { params: { phone } })
}

/** 验证码 / 密码登录 */
export async function login(payload: LoginReq): Promise<LoginRespData> {
  const { data } = await http.post<LoginRespData>('/user/login', payload)
  return data
}

/** 访客体验登录（一键体验 / 预置达人） */
export async function demoLogin(payload: DemoLoginReq): Promise<LoginRespData> {
  const { data } = await http.post<LoginRespData>('/user/demo-login', payload)
  return data
}

/** 退出登录 */
export async function logout(): Promise<void> {
  await http.post<null>('/user/logout')
}

/** 当前登录用户 */
export async function getMe(): Promise<SimpleUser> {
  const { data } = await http.get<SimpleUser>('/user/me')
  return data
}

/** 查询他人简略信息 */
export async function getUserById(id: number | string): Promise<SimpleUser | null> {
  const { data } = await http.get<SimpleUser | null>(`/user/${id}`)
  return data
}

/** 查询用户资料详情 */
export async function getUserInfoById(id: number | string): Promise<UserInfo | null> {
  const { data } = await http.get<UserInfo | null>(`/user/info/${id}`)
  return data
}

/** 每日签到 */
export async function signIn(): Promise<void> {
  await http.post<null>('/user/sign')
}

/** 当月连续签到天数 */
export async function getSignCount(): Promise<number> {
  const { data } = await http.get<number>('/user/sign/count')
  return data ?? 0
}
