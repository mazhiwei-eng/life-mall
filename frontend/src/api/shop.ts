import { http } from './request'
import type { Shop, ShopSortBy, ShopType } from '@/types/api'

/** 商户分类列表（10 个分类） */
export async function getShopTypes(): Promise<ShopType[]> {
  const { data } = await http.get<ShopType[]>('/shop-type/list')
  return data ?? []
}

export interface QueryShopsByTypeParams {
  typeId: number | string
  current?: number
  sortBy?: ShopSortBy
  x?: number
  y?: number
}

/** 按分类分页查询商户（支持 distance / comments / score 排序） */
export async function getShopsByType(params: QueryShopsByTypeParams): Promise<Shop[]> {
  const { data } = await http.get<Shop[]>('/shop/of/type', {
    typeId: params.typeId,
    current: params.current ?? 1,
    sortBy: params.sortBy || undefined,
    x: params.x,
    y: params.y,
  })
  return data ?? []
}

/** 全局关键词搜索商户 */
export async function searchShops(params: { name: string; current?: number }): Promise<Shop[]> {
  const { data } = await http.get<Shop[]>('/shop/of/name', {
    name: params.name,
    current: params.current ?? 1,
  })
  return data ?? []
}

/** 商户详情 */
export async function getShopById(id: number | string): Promise<Shop> {
  const { data } = await http.get<Shop>(`/shop/${id}`)
  return data
}
