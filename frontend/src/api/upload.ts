import { http } from './request'

/** 上传探店笔记图片，返回可直接用于 <img :src> 的完整 OSS URL 或 /imgs/... 路径 */
export async function uploadBlogImage(file: File): Promise<string> {
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await http.post<string>('/upload/blog', formData, {
    timeout: 30000,
  })
  return data
}

/** 删除未发布笔记中的图片（name 为 URL 或相对路径） */
export async function deleteBlogImage(name: string): Promise<void> {
  await http.get<null>('/upload/blog/delete', { name })
}
