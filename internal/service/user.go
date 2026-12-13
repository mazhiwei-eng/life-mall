package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/duke-git/lancet/v2/random"
	"github.com/jinzhu/copier"
	"github.com/pkg/errors"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"life-mall/api/v1"
	"life-mall/internal/base/constants"
	"life-mall/internal/base/jwtauth"
	"life-mall/internal/base/password"
	"life-mall/internal/base/ratelimit"
	"life-mall/internal/base/regex_utils"
	"life-mall/internal/base/user_holder"
	"life-mall/internal/model"
)

type UserService interface {
	SendCode(ctx context.Context, req *v1.SendCodeReq) error
	Login(ctx context.Context, req *v1.LoginReq) (*v1.LoginRespData, error)
	DemoLogin(ctx context.Context, req *v1.DemoLoginReq, clientIP string) (*v1.LoginRespData, error)
	Logout(ctx context.Context, token string, refreshToken string) error
	Refresh(ctx context.Context, refreshToken string) (*v1.LoginRespData, error)
	Me(ctx context.Context) (*v1.SimpleUser, error)
	QueryUserByID(ctx context.Context, userID uint64) (*v1.SimpleUser, error)
	QueryUserInfoByID(ctx context.Context, userID uint64) (*model.UserInfo, error)
	Sign(ctx context.Context) error
	SignCount(ctx context.Context) (int, error)
}

func (s *userService) SignCount(ctx context.Context) (int, error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return 0, v1.ErrCanNotGetUser
	}
	now := time.Now()
	keySuffix := now.Format("200601")
	dayOfMonth := now.Day()
	key := constants.RedisUserSignKey + strconv.FormatUint(*user.ID, 10) + ":" + keySuffix
	result, err := s.rdb.BitField(ctx, key,
		"GET", fmt.Sprintf("u%d", dayOfMonth), 0,
	).Result()
	if errors.Is(err, redis.Nil) || len(result) == 0 {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	num := result[0]
	if num == 0 {
		return 0, nil
	}

	var count int
	for {
		if (num & 1) == 0 {
			break
		} else {
			count++
		}
		num >>= 1
	}
	return count, nil
}

type userService struct {
	*Service
}

func NewUserService(service *Service) UserService {
	return &userService{
		Service: service,
	}
}

func (s *userService) SendCode(ctx context.Context, req *v1.SendCodeReq) error {
	// 1. 校验手机号
	if regex_utils.IsPhoneInvalid(req.Phone) {
		// 2. 如果不符合，返回错误信息
		return v1.ErrPhoneIsInvalid
	}
	// 3. 生产环境未接入短信网关时直接友好报错，避免用户干等收不到的短信
	if s.conf.GetString("env") == "prod" && !s.conf.GetBool("auth.sms.enabled") {
		return v1.ErrSmsNotEnabled
	}
	// 4. 生成验证码：生产环境随机 6 位；开发环境固定 123456 方便联调
	var code string
	if s.conf.GetString("env") == "prod" {
		code = random.RandNumeral(6)
	} else {
		code = "123456"
	}

	// 5. 保存验证码到 redis
	key := constants.RedisLoginCodeKey + req.Phone
	if err := s.rdb.Set(ctx, key, code, constants.RedisLoginCodeTTL).Err(); err != nil {
		return err
	}

	// 6. 发送验证码，接入第三方服务
	s.logger.Info("发送短信验证码成功", zap.String("验证码：", code))
	// 返回 ok
	return nil
}

func (s *userService) Login(ctx context.Context, req *v1.LoginReq) (*v1.LoginRespData, error) {
	// 1. 校验手机号
	if regex_utils.IsPhoneInvalid(req.Phone) {
		// 2. 如果不符合，返回错误信息
		return nil, v1.ErrPhoneIsInvalid
	}

	// 3. 校验验证码或密码
	var user *model.User
	var err error
	if req.Code != "" {
		key := constants.RedisLoginCodeKey + req.Phone
		cacheCode, getErr := s.rdb.Get(ctx, key).Result()
		if getErr != nil {
			return nil, v1.ErrCodeIsInvalid
		}
		if cacheCode != req.Code {
			return nil, v1.ErrCodeIsInvalid
		}
		// 验证码一次性有效，验证通过后立即删除防止重放
		_ = s.rdb.Del(ctx, key).Err()
		user, err = s.query.User.Where(s.query.User.Phone.Eq(req.Phone)).First()
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if user == nil {
			user, err = s.createUserWithPhone(req.Phone)
			if err != nil {
				return nil, err
			}
		}
	} else if req.Password != nil && *req.Password != "" {
		user, err = s.query.User.Where(s.query.User.Phone.Eq(req.Phone)).First()
		if err != nil {
			return nil, v1.ErrPasswordIsInvalid
		}
		// 生产环境仅允许 bcrypt 哈希比对，禁止明文密码登录
		if user.Password == nil || !password.Verify(*user.Password, *req.Password) {
			return nil, v1.ErrPasswordIsInvalid
		}
	} else {
		return nil, v1.ErrCodeIsInvalid
	}

	return s.issueToken(ctx, user, false)
}

// DemoLogin 访客体验登录：guest 一键创建独立体验账号；preset 登录白名单预置达人账号。
func (s *userService) DemoLogin(ctx context.Context, req *v1.DemoLoginReq, clientIP string) (*v1.LoginRespData, error) {
	if !s.conf.GetBool("auth.demo.enabled") {
		return nil, v1.ErrDemoLoginDisabled
	}
	if req == nil {
		req = &v1.DemoLoginReq{}
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "guest"
	}

	switch mode {
	case "guest":
		if err := s.checkGuestQuota(ctx, clientIP); err != nil {
			return nil, err
		}
		user, err := s.createDemoGuestUser(ctx)
		if err != nil {
			return nil, err
		}
		s.bootstrapDemoFollowee(ctx, user.ID)
		s.logger.Info("体验访客登录成功",
			zap.Uint64("userId", user.ID),
			zap.String("nickname", derefString(user.NickName)),
		)
		return s.issueToken(ctx, user, true)
	case "preset":
		accountKey := strings.ToLower(strings.TrimSpace(req.AccountKey))
		userID, ok := constants.DemoPresetAccounts[accountKey]
		if !ok {
			return nil, v1.ErrDemoAccountNotSupported
		}
		user, err := s.query.User.Where(s.query.User.ID.Eq(userID)).First()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, v1.ErrDemoAccountNotSupported
		}
		if err != nil {
			return nil, err
		}
		return s.issueToken(ctx, user, true)
	default:
		return nil, v1.ErrDemoAccountNotSupported
	}
}

// issueToken 签发固定有效期 JWT；用户身份不再存储到 Redis 登录 Hash。
func (s *userService) issueToken(ctx context.Context, user *model.User, isDemo bool) (*v1.LoginRespData, error) {
	if user == nil {
		return nil, v1.ErrCanNotGetUser
	}
	var simpleUser v1.SimpleUser
	if err := copier.Copy(&simpleUser, user); err != nil {
		return nil, err
	}
	if simpleUser.NickName == nil {
		fallback := constants.UserNickNamePrefix + strconv.FormatUint(user.ID, 10)
		simpleUser.NickName = &fallback
	}
	pair, err := s.tokens.CreateSession(ctx, &simpleUser, isDemo)
	if err != nil {
		return nil, err
	}
	return loginResponse(pair), nil
}

func loginResponse(pair *jwtauth.TokenPair) *v1.LoginRespData {
	return &v1.LoginRespData{Token: pair.AccessToken, User: pair.User, IsDemo: pair.IsDemo,
		RefreshToken: pair.RefreshToken, RefreshExpiresAt: pair.RefreshExpiresAt}
}

func (s *userService) Refresh(ctx context.Context, refreshToken string) (*v1.LoginRespData, error) {
	pair, err := s.tokens.Refresh(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	return loginResponse(pair), nil
}

// checkGuestQuota 按客户端 IP 限制「一键体验建号」频次，防止恶意脚本刷爆 tb_user 表。
func (s *userService) checkGuestQuota(ctx context.Context, clientIP string) error {
	limit := s.conf.GetInt("auth.demo.guest_hourly_limit_per_ip")
	if limit <= 0 {
		limit = 10
	}
	if strings.TrimSpace(clientIP) == "" {
		clientIP = "unknown"
	}
	allowed, _, err := ratelimit.Consume(ctx, s.rdb, constants.RedisDemoGuestLimitKey+clientIP, limit, time.Hour)
	if err != nil {
		// Redis 异常时放行，避免影响体验登录主链路
		s.logger.Warn("体验账号限流计数失败", zap.Error(err))
		return nil
	}
	if !allowed {
		return v1.ErrDemoGuestTooFrequent
	}
	return nil
}

// createDemoGuestUser 创建一个全新的体验访客账号（虚拟手机号 199+8 位随机数字，冲突最多重试 3 次）。
func (s *userService) createDemoGuestUser(ctx context.Context) (*model.User, error) {
	var lastErr error
	for attempt := 0; attempt < constants.DemoGuestMaxCreateTry; attempt++ {
		phone := constants.DemoGuestPhonePrefix + random.RandNumeral(8)
		nickname := constants.DemoGuestNicknamePrefix + random.RandString(6)
		icon := constants.DemoGuestDefaultIcon
		user := model.User{
			Phone:    phone,
			NickName: &nickname,
			Icon:     &icon,
		}
		if err := s.query.User.WithContext(ctx).Save(&user); err != nil {
			lastErr = err
			continue
		}
		// 补齐用户资料，保证个人中心与访客主页正常展示
		followee := uint32(len(constants.DemoGuestFolloweeIDs))
		_ = s.query.UserInfo.WithContext(ctx).Save(&model.UserInfo{
			UserID:    user.ID,
			City:      stringPtr(constants.DemoGuestCity),
			Introduce: stringPtr(constants.DemoGuestIntroduce),
			Fans:      uint32Ptr(0),
			Followee:  &followee,
		})
		return &user, nil
	}
	if lastErr == nil {
		lastErr = errors.New("体验账号创建失败")
	}
	return nil, fmt.Errorf("体验账号创建失败: %w", lastErr)
}

// bootstrapDemoFollowee 体验访客默认关注种子达人，并将其历史笔记同步到访客 Feed 收件箱，
// 确保新访客一登录点开「关注动态」就有真实内容可看。
func (s *userService) bootstrapDemoFollowee(ctx context.Context, userID uint64) {
	followeeIDs := constants.DemoGuestFolloweeIDs
	if len(followeeIDs) == 0 {
		return
	}
	userIDStr := strconv.FormatUint(userID, 10)
	members := make([]any, 0, len(followeeIDs))
	for _, followeeID := range followeeIDs {
		if followeeID == userID {
			continue
		}
		existCount, err := s.query.Follow.
			Where(s.query.Follow.UserID.Eq(userID)).
			Where(s.query.Follow.FollowUserID.Eq(followeeID)).
			Count()
		if err == nil && existCount == 0 {
			if saveErr := s.query.Follow.Save(&model.Follow{UserID: userID, FollowUserID: followeeID}); saveErr != nil {
				s.logger.Warn("体验访客默认关注失败", zap.Uint64("followeeId", followeeID), zap.Error(saveErr))
			}
		}
		members = append(members, strconv.FormatUint(followeeID, 10))
	}

	pipe := s.rdb.Pipeline()
	if len(members) > 0 {
		pipe.SAdd(ctx, constants.RedisFollowKey+userIDStr, members...)
	}
	// 将种子达人历史笔记回填到访客收件箱 ZSet
	blogs, err := s.query.Blog.Where(s.query.Blog.UserID.In(followeeIDs...)).Find()
	if err == nil {
		for _, blog := range blogs {
			score := float64(time.Now().UnixMilli())
			if blog.CreateTime != nil {
				score = float64(blog.CreateTime.UnixMilli())
			}
			pipe.ZAdd(ctx, constants.RedisBlogFeedKey+userIDStr, redis.Z{
				Score:  score,
				Member: strconv.FormatUint(blog.ID, 10),
			})
		}
	}
	if _, err := pipe.Exec(ctx); err != nil {
		s.logger.Warn("体验访客关注动态预热失败", zap.Error(err))
	}
}

func (s *userService) Logout(ctx context.Context, token string, refreshToken string) error {
	if err := s.tokens.Revoke(ctx, token); err != nil {
		return err
	}
	return s.tokens.RevokeRefresh(ctx, refreshToken)
}

func (s *userService) QueryUserInfoByID(_ context.Context, userID uint64) (*model.UserInfo, error) {
	info, err := s.query.UserInfo.Where(s.query.UserInfo.UserID.Eq(userID)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return info, nil
}

func (s *userService) Me(ctx context.Context) (*v1.SimpleUser, error) {
	user := user_holder.GetUser(ctx)
	if user == nil {
		return nil, v1.ErrCanNotGetUser
	}
	return user, nil
}

func (s *userService) QueryUserByID(ctx context.Context, userID uint64) (*v1.SimpleUser, error) {
	user, err := s.query.User.Where(s.query.User.ID.Eq(userID)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &v1.SimpleUser{
		ID:       &user.ID,
		NickName: user.NickName,
		Icon:     user.Icon,
	}, nil
}

func (s *userService) createUserWithPhone(phone string) (*model.User, error) {
	// 1. 创建用户
	nickname := constants.UserNickNamePrefix + random.RandString(10)
	user := model.User{
		Phone:    phone,
		NickName: &nickname,
	}
	// 2. 保存用户
	if err := s.query.User.Save(&user); err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *userService) Sign(ctx context.Context) error {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return v1.ErrCanNotGetUser
	}
	now := time.Now()
	keySuffix := now.Format("200601")
	key := constants.RedisUserSignKey + strconv.FormatUint(*user.ID, 10) + ":" + keySuffix
	dayOfMonth := now.Day()
	return s.rdb.SetBit(ctx, key, int64(dayOfMonth-1), 1).Err()
}

func stringPtr(v string) *string {
	return &v
}

func uint32Ptr(v uint32) *uint32 {
	return &v
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
