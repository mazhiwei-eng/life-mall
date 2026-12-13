import { http } from './request'
import type { SimpleUser } from '@/types/api'

/** 是否已关注某用户（未登录返回 false） */
export async function isFollowing(userId: number | string): Promise<boolean> {
  const { data } = await http.get<boolean>(`/follow/or/not/${userId}`)
  return Boolean(data)
}

/** 关注 / 取消关注 */
export async function follow(userId: number | string, isFollow: boolean): Promise<void> {
  await http.put<null>(`/follow/${userId}/${isFollow}`)
}

/** 共同关注列表 */
export async function getCommonFollows(userId: number | string): Promise<SimpleUser[]> {
  const { data } = await http.get<SimpleUser[]>(`/follow/common/${userId}`)
  return data ?? []
}
