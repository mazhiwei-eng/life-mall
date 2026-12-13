/**
 * 严格对齐 Go 后端 api/v1 与 internal/model 的 TypeScript 类型。
 * 注意：所有可能超过 JS 安全整数范围的 64 位 ID（如秒杀订单 ID）后端均以字符串返回。
 */

/** 后端统一响应体 */
export interface ApiResponse<T = unknown> {
  success: boolean
  errorMsg?: string
  data?: T
  total?: number
}

/** 简单用户信息（Redis 登录态缓存） */
export interface SimpleUser {
  id: number
  nickName?: string | null
  icon?: string | null
}

/** 用户资料详情（tb_user_info），未初始化时为 null */
export interface UserInfo {
  userId: number
  city?: string | null
  introduce?: string | null
  fans?: number | null
  followee?: number | null
  gender?: number | null
  birthday?: string | null
  credits?: number | null
  level?: number | null
}

/** 商户分类（tb_shop_type） */
export interface ShopType {
  id: number
  name?: string | null
  icon?: string | null
  sort?: number | null
}

/** 商户（tb_shop），distance 单位：米（按距离排序/GEO 检索时由后端填充） */
export interface Shop {
  id: number
  name: string
  typeId: number
  images: string
  area?: string | null
  address: string
  x: number
  y: number
  avgPrice?: number | null
  sold: number
  comments: number
  score: number
  openHours?: string | null
  distance: number
}

/** 探店笔记（tb_blog + 聚合字段） */
export interface Blog {
  id: number
  shopId: number
  userId: number
  title: string
  images: string
  content: string
  liked?: number | null
  collected?: number | null
  comments?: number | null
  createTime?: string | null
  icon?: string | null
  name?: string | null
  isLike: boolean
  isCollect: boolean
}

/** 关注 Feed 流滚动游标结果 */
export interface ScrollResult<T> {
  list: T[]
  minTime: number
  offset: number
  lastId: number
}

/** 代金券（含秒杀扩展字段） */
export interface Voucher {
  id: number
  shopId?: number | null
  title: string
  subTitle?: string | null
  rules?: string | null
  payValue: number
  actualValue: number
  /** 0 普通券；1 秒杀券 */
  type: number
  /** 1 上架；2 下架；3 过期 */
  status?: number | null
  stock: number
  beginTime?: string
  endTime?: string
}

/** 我的优惠券订单列表项（id 为字符串，防 64 位精度丢失） */
export interface MyVoucherOrderItem {
  id: string
  voucherId: number
  shopId: number
  shopName: string
  voucherTitle: string
  subTitle: string
  /** 单位：分 */
  payValue: number
  /** 单位：分 */
  actualValue: number
  /** 1 余额 2 支付宝 3 微信 */
  payType: number
  /** 1 未支付 2 已支付 3 已核销 4 已取消 5 退款中 6 已退款 */
  status: number
  /** 秒杀异步出单中 */
  pending: boolean
  createTime?: string | null
}

/** 登录响应（体验登录会额外返回 user 与 isDemo） */
export interface LoginRespData {
  token: string
  user?: SimpleUser
  isDemo?: boolean
}

export interface DemoLoginReq {
  mode?: 'guest' | 'preset'
  accountKey?: string
}

export interface LoginReq {
  phone: string
  code?: string
  password?: string
}

export interface SaveBlogReq {
  shopId: number
  title: string
  images: string
  content: string
}

export type ShopSortBy = '' | 'distance' | 'comments' | 'score'
