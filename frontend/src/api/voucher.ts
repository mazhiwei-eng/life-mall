import { http } from './request'
import type { MyVoucherOrderItem, Voucher } from '@/types/api'

/** 商户优惠券列表（含秒杀券库存与起止时间） */
export async function getVouchersByShop(shopId: number | string): Promise<Voucher[]> {
  const { data } = await http.get<Voucher[]>(`/voucher/list/${shopId}`)
  return data ?? []
}

/**
 * 秒杀下单。
 * 后端返回 64 位订单 ID 字符串（避免 JS Number 精度丢失），前端全程按 string 处理。
 */
export async function seckillVoucher(voucherId: number | string): Promise<string> {
  const { data } = await http.post<string>(`/voucher-order/seckill/${voucherId}`)
  return String(data)
}

/** 我的优惠券订单列表（新增接口） */
export async function getMyVoucherOrders(current = 1): Promise<MyVoucherOrderItem[]> {
  const { data } = await http.get<MyVoucherOrderItem[]>('/voucher-order/of/me', { current })
  return data ?? []
}
