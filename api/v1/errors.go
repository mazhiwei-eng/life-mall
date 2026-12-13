package v1

var (
	ErrBlogNotFound = newError(1001, "博文不存在")
	ErrShopNotFound = newError(1002, "商铺不存在")

	ErrPhoneIsInvalid    = newError(1101, "手机号格式错误")
	ErrCodeIsInvalid     = newError(1102, "验证码错误")
	ErrCanNotGetUser     = newError(1103, "获取用户信息失败")
	ErrPasswordIsInvalid = newError(1104, "账号或密码错误")

	ErrSeckillNotStart   = newError(1201, "秒杀尚未开始")
	ErrSeckillIsEnd      = newError(1202, "秒杀已经结束")
	ErrInsufficientStock = newError(1203, "库存不足")
	ErrAlreadySeckill    = newError(1204, "用户已经购买过一次")
	ErrNotAllowDoubleBuy = newError(1205, "不能重复下单")

	ErrIncorrectFilename    = newError(1301, "错误的文件名称")
	ErrStorageNotConfigured = newError(1302, "图片存储未完成配置")

	ErrDemoLoginDisabled       = newError(1401, "演示登录模式未开启")
	ErrDemoAccountNotSupported = newError(1402, "不支持的演示账号")
	ErrDemoGuestTooFrequent    = newError(1403, "体验账号创建过于频繁，请使用预置账号或稍后再试")
	ErrSmsNotEnabled           = newError(1404, "当前演示环境暂未开通短信服务，请使用「一键体验登录」")

	ErrTooManyRequests = newError(1429, "操作太频繁了，请稍后再试")
	ErrAdminDisabled   = newError(1501, "管理接口未启用")
	ErrNoAdminAuth     = newError(1502, "无管理员权限")
)
