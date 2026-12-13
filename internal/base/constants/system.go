package constants

const (
	UserNickNamePrefix     = "user_"
	DefaultPageSize        = 5
	MaxPageSize            = 10
	InfluencerFanThreshold = 100 // 大V粉丝数阈值（超出后切读时补拉）

	SeckillExchangeName = "seckill.order.exchange"
	SeckillQueueName    = "seckill.order.queue"
	SeckillRoutingKey   = "seckill.order.create"
)

// 访客「演示账号 / 体验登录」相关常量
const (
	DemoGuestPhonePrefix    = "199"                          // 虚拟手机号前缀
	DemoGuestNicknamePrefix = "体验官_"                         // 访客昵称前缀
	DemoGuestDefaultIcon    = "/imgs/icons/default-icon.png" // 访客默认头像
	DemoGuestMaxCreateTry   = 3                              // 虚拟手机号冲突重试次数
	RedisDemoGuestLimitKey  = "demo:guest:ip:"               // 访客建号 IP 限流 key 前缀

	DemoGuestCity      = "杭州"
	DemoGuestIntroduce = "一键体验访客，欢迎逛逛 LifeMall 生活商城～"
)

// DemoPresetAccounts 预置达人账号白名单，防止通过任意用户 ID 越权登录。
var DemoPresetAccounts = map[string]uint64{
	"keke":    2, // 可可今天不吃肉
	"xiaoyu":  1, // 小鱼同学
	"keaiduo": 5, // 可爱多
}

// DemoGuestFolloweeIDs 体验访客默认关注的种子达人（保证「关注动态」有历史笔记可看）。
var DemoGuestFolloweeIDs = []uint64{1, 2}
