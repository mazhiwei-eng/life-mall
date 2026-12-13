package service

import (
	"context"
	"errors"
	v1 "life-mall/api/v1"
	"life-mall/internal/base/constants"
	"life-mall/internal/base/user_holder"
	"life-mall/internal/model"
	"gorm.io/gorm"
	"strconv"
)

type FollowService interface {
	Follow(ctx context.Context, followUserID uint64, follow bool) error
	IsFollow(ctx context.Context, followUserID uint64) (bool, error)
	FollowCommons(ctx context.Context, id uint64) ([]*v1.SimpleUser, error)
}

func NewFollowService(
	service *Service,
) FollowService {
	srv := &followService{
		Service: service,
	}
	srv.warmupInfluencers(context.Background())
	return srv
}

type followService struct {
	*Service
}

// warmupInfluencers scans tb_user_info for authors whose fans >= InfluencerFanThreshold on startup.
func (s *followService) warmupInfluencers(ctx context.Context) {
	threshold := uint32(constants.InfluencerFanThreshold)
	infos, err := s.query.UserInfo.Where(s.query.UserInfo.Fans.Gte(threshold)).Find()
	if err != nil || len(infos) == 0 {
		return
	}
	members := make([]any, 0, len(infos))
	for _, info := range infos {
		members = append(members, strconv.FormatUint(info.UserID, 10))
	}
	_ = s.rdb.SAdd(ctx, constants.RedisInfluencerSetKey, members...).Err()
}

func (s *followService) syncFanAndInfluencerState(ctx context.Context, targetUserID uint64) {
	followCount, err := s.query.Follow.Where(s.query.Follow.FollowUserID.Eq(targetUserID)).Count()
	if err != nil {
		return
	}
	info, infoErr := s.query.UserInfo.Where(s.query.UserInfo.UserID.Eq(targetUserID)).First()
	effectiveFans := followCount
	if errors.Is(infoErr, gorm.ErrRecordNotFound) {
		fansVal := uint32(followCount)
		_ = s.query.UserInfo.Save(&model.UserInfo{
			UserID: targetUserID,
			Fans:   &fansVal,
		})
	} else if infoErr == nil && info != nil {
		// Preserve higher manual seed value if seeded as influencer, otherwise sync to real count
		if info.Fans != nil && int64(*info.Fans) > effectiveFans {
			effectiveFans = int64(*info.Fans)
		} else {
			fansVal := uint32(followCount)
			_, _ = s.query.UserInfo.Where(s.query.UserInfo.UserID.Eq(targetUserID)).Update(s.query.UserInfo.Fans, fansVal)
		}
	}

	targetStr := strconv.FormatUint(targetUserID, 10)
	if effectiveFans >= int64(constants.InfluencerFanThreshold) {
		_ = s.rdb.SAdd(ctx, constants.RedisInfluencerSetKey, targetStr).Err()
	} else {
		_ = s.rdb.SRem(ctx, constants.RedisInfluencerSetKey, targetStr).Err()
	}
}

func (s *followService) Follow(ctx context.Context, followUserID uint64, follow bool) error {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return v1.ErrCanNotGetUser
	}
	userID := *user.ID
	if userID == followUserID {
		return errors.New("不能关注自己")
	}
	key := constants.RedisFollowKey + strconv.FormatUint(userID, 10)
	followIDStr := strconv.FormatUint(followUserID, 10)

	if follow {
		existCount, err := s.query.Follow.
			Where(s.query.Follow.UserID.Eq(userID)).
			Where(s.query.Follow.FollowUserID.Eq(followUserID)).
			Count()
		if err != nil {
			return err
		}
		if existCount == 0 {
			if err := s.query.Follow.Save(&model.Follow{UserID: userID, FollowUserID: followUserID}); err != nil {
				return err
			}
		}
		if err := s.rdb.SAdd(ctx, key, followIDStr).Err(); err != nil {
			return err
		}
	} else {
		if _, err := s.query.Follow.
			Where(s.query.Follow.UserID.Eq(userID)).
			Where(s.query.Follow.FollowUserID.Eq(followUserID)).
			Delete(); err != nil {
			return err
		}
		if err := s.rdb.SRem(ctx, key, followIDStr).Err(); err != nil {
			return err
		}
		// Clean unfollowed author's pushed blogs from follower's personal inbox
		if authorBlogs, dbErr := s.query.Blog.Select(s.query.Blog.ID).Where(s.query.Blog.UserID.Eq(followUserID)).Find(); dbErr == nil && len(authorBlogs) > 0 {
			members := make([]any, 0, len(authorBlogs))
			for _, b := range authorBlogs {
				members = append(members, strconv.FormatUint(b.ID, 10))
			}
			_ = s.rdb.ZRem(ctx, constants.RedisBlogFeedKey+strconv.FormatUint(userID, 10), members...).Err()
		}
	}

	s.syncFanAndInfluencerState(ctx, followUserID)
	return nil
}

func (s *followService) IsFollow(ctx context.Context, followUserID uint64) (bool, error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return false, nil
	}
	userID := *user.ID
	count, err := s.query.Follow.
		Where(s.query.Follow.UserID.Eq(userID)).
		Where(s.query.Follow.FollowUserID.Eq(followUserID)).Count()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *followService) ensureFollowSetWarmed(ctx context.Context, userID uint64) {
	key := constants.RedisFollowKey + strconv.FormatUint(userID, 10)
	if exist, err := s.rdb.Exists(ctx, key).Result(); err == nil && exist == 0 {
		if follows, dbErr := s.query.Follow.Where(s.query.Follow.UserID.Eq(userID)).Find(); dbErr == nil && len(follows) > 0 {
			members := make([]any, 0, len(follows))
			for _, f := range follows {
				members = append(members, strconv.FormatUint(f.FollowUserID, 10))
			}
			_ = s.rdb.SAdd(ctx, key, members...).Err()
		}
	}
}

func (s *followService) FollowCommons(ctx context.Context, id uint64) ([]*v1.SimpleUser, error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return nil, v1.ErrCanNotGetUser
	}
	userID := *user.ID
	s.ensureFollowSetWarmed(ctx, userID)
	s.ensureFollowSetWarmed(ctx, id)
	key := constants.RedisFollowKey + strconv.FormatUint(userID, 10)
	key2 := constants.RedisFollowKey + strconv.FormatUint(id, 10)
	interset, err := s.rdb.SInter(ctx, key, key2).Result()
	if err != nil {
		return nil, err
	}
	if len(interset) == 0 {
		return []*v1.SimpleUser{}, nil
	}

	ids := make([]uint64, 0, len(interset))
	for _, idStr := range interset {
		parsedID, parseErr := strconv.ParseUint(idStr, 10, 64)
		if parseErr != nil {
			continue
		}
		ids = append(ids, parsedID)
	}
	if len(ids) == 0 {
		return []*v1.SimpleUser{}, nil
	}
	users, err := s.query.User.Where(s.query.User.ID.In(ids...)).Find()
	if err != nil {
		return nil, err
	}

	simpleUsers := make([]*v1.SimpleUser, len(users))
	for i, u := range users {
		simpleUsers[i] = &v1.SimpleUser{
			ID:       &u.ID,
			NickName: u.NickName,
			Icon:     u.Icon,
		}
	}
	return simpleUsers, nil
}
