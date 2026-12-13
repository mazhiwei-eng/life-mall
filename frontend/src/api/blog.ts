import { http } from './request'
import type { Blog, SaveBlogReq, ScrollResult, SimpleUser } from '@/types/api'

/** 热门探店笔记分页 */
export async function getHotBlogs(current = 1): Promise<Blog[]> {
  const { data } = await http.get<Blog[]>('/blog/hot', { current })
  return data ?? []
}

/** 商户关联探店笔记分页（新增接口） */
export async function getBlogsByShop(params: { shopId: number | string; current?: number }): Promise<Blog[]> {
  const { data } = await http.get<Blog[]>('/blog/of/shop', {
    shopId: params.shopId,
    current: params.current ?? 1,
  })
  return data ?? []
}

export interface FollowFeedCursor {
  lastId: number
  offset: number
  cursorId: number
}

/** 关注 Feed 流（复合游标分页）；无更多数据时后端 data 为 null */
export async function getFollowFeed(cursor: FollowFeedCursor): Promise<ScrollResult<Blog> | null> {
  const { data } = await http.get<ScrollResult<Blog> | null>('/blog/of/follow', {
    lastId: cursor.lastId,
    offset: cursor.offset,
    cursorId: cursor.cursorId,
  })
  return data ?? null
}

/** 我的笔记 */
export async function getMyBlogs(current = 1): Promise<Blog[]> {
  const { data } = await http.get<Blog[]>('/blog/of/me', { current })
  return data ?? []
}

/** 指定用户的笔记 */
export async function getBlogsByUser(params: { id: number | string; current?: number }): Promise<Blog[]> {
  const { data } = await http.get<Blog[]>('/blog/of/user', {
    id: params.id,
    current: params.current ?? 1,
  })
  return data ?? []
}

/** 笔记详情 */
export async function getBlogById(id: number | string): Promise<Blog> {
  const { data } = await http.get<Blog>(`/blog/${id}`)
  return data
}

/** 笔记点赞 Top5 用户 */
export async function getBlogLikes(id: number | string): Promise<SimpleUser[]> {
  const { data } = await http.get<SimpleUser[]>(`/blog/likes/${id}`)
  return data ?? []
}

/** 发布探店笔记，返回 blogId */
export async function saveBlog(payload: SaveBlogReq): Promise<number> {
  const { data } = await http.post<number>('/blog', payload)
  return data
}

/** 点赞 / 取消点赞 */
export async function likeBlog(id: number | string): Promise<void> {
  await http.put<null>(`/blog/like/${id}`)
}

/** 收藏 / 取消收藏 */
export async function collectBlog(id: number | string): Promise<void> {
  await http.put<null>(`/blog/collect/${id}`)
}
