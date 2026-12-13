package service

import (
	"context"
	_ "embed"
	"errors"
	"github.com/redis/go-redis/v9"
	v1 "life-mall/api/v1"
	"life-mall/internal/base/bloom"
	"life-mall/internal/base/constants"
	"life-mall/internal/base/feed_merge"
	"life-mall/internal/base/user_holder"
	"life-mall/internal/model"
	"life-mall/pkg/scheduler"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	hotWeightLike    = 1.0
	hotWeightCollect = 2.0
	hotWeightComment = 1.5
	hotBaseScore     = 1.0
	hotGravity       = 1.2
	feedPageSize     = 2
)

var (
	toggleInteractionScript = redis.NewScript(`
local score = redis.call('ZSCORE', KEYS[1], ARGV[1])
local delta = 0
if not score then
    redis.call('ZADD', KEYS[1], tonumber(ARGV[3]), ARGV[1])
    delta = 1
else
    redis.call('ZREM', KEYS[1], ARGV[1])
    delta = -1
end
redis.call('HINCRBY', KEYS[2], ARGV[2], delta)
redis.call('RPUSH', KEYS[3], ARGV[4] .. ':' .. ARGV[2] .. ':' .. ARGV[1] .. ':' .. tostring(delta) .. ':' .. ARGV[3])
redis.call('SADD', KEYS[4], ARGV[2])
return delta
`)

	flushInteractionScript = redis.NewScript(`
local likeDeltas = redis.call('HGETALL', KEYS[1])
if #likeDeltas > 0 then
    redis.call('DEL', KEYS[1])
end
local collectDeltas = redis.call('HGETALL', KEYS[2])
if #collectDeltas > 0 then
    redis.call('DEL', KEYS[2])
end
local events = redis.call('LRANGE', KEYS[3], 0, -1)
if #events > 0 then
    redis.call('DEL', KEYS[3])
end
return { likeDeltas, collectDeltas, events }
`)
)

type BlogService interface {
	SaveBlog(ctx context.Context, blog *model.Blog) (uint64, error)
	LikeBlog(ctx context.Context, id uint64) error
	CollectBlog(ctx context.Context, id uint64) error
	QueryMyBlog(ctx context.Context, current int) ([]*model.Blog, error)
	QueryHotBlog(ctx context.Context, current int) ([]*model.Blog, error)
	QueryBlogById(ctx context.Context, id uint64) (*model.Blog, error)
	QueryBlogLikes(ctx context.Context, id uint64) ([]*v1.SimpleUser, error)
	QueryBlogByUserID(ctx context.Context, id uint64, current int) ([]*model.Blog, error)
	QueryBlogByShopID(ctx context.Context, shopID int64, current int) ([]*model.Blog, error)
	QueryBlogOfFollow(ctx context.Context, max int64, offset int, cursorID uint64) (*v1.ScrollResult[model.Blog], error)
}

type blogService struct {
	*Service
	bloom   *bloom.Filter
	flushMu sync.Mutex
}

func NewBlogService(
	service *Service,
	bloomFilter *bloom.Filter,
	sched *scheduler.Scheduler,
) BlogService {
	srv := &blogService{
		Service: service,
		bloom:   bloomFilter,
	}
	srv.bootstrapBlogs(context.Background())

	if sched != nil {
		// 1. 窗口聚合写合并任务：每 3 秒将 Redis 增量缓冲与互动明细批量回写 MySQL
		sched.Register("blog-interaction-write-behind", 3*time.Second, false, srv.FlushInteractionWindow)
		// 2. 脏条目驱动的热榜重算任务：每 10 秒按权重与重力时间衰减公式批量重算脏笔记热度
		sched.Register("blog-hot-rank-recalc", 10*time.Second, true, srv.RecalcDirtyHotBlogs)
		// 3. 头部榜单定时自然衰减：每 5 分钟将当前热榜 Top 200 放入脏集合，防止无人互动的旧热帖不衰减霸榜
		sched.Register("blog-hot-top-decay", 5*time.Minute, false, srv.MarkTopHotBlogsDirty)
		// 4. MySQL 真值定时对账任务：每 60 秒校验并修正缓存漂移与派生统计列
		sched.Register("blog-truth-reconcile", 60*time.Second, false, srv.ReconcileBlogInteractions)
	}
	return srv
}

// bootstrapBlogs warms up blog Bloom Filter, seeds initial like truth rows if empty, and populates outboxes/hot dirty set.
func (s *blogService) bootstrapBlogs(ctx context.Context) {
	blogs, err := s.query.Blog.Find()
	if err != nil || len(blogs) == 0 {
		return
	}

	var likeTableCount int64
	_ = s.db.Model(&model.BlogLike{}).Count(&likeTableCount).Error

	ids := make([]uint64, 0, len(blogs))
	dirtyMembers := make([]any, 0, len(blogs))
	pipe := s.rdb.Pipeline()

	for _, b := range blogs {
		ids = append(ids, b.ID)
		idStr := strconv.FormatUint(b.ID, 10)
		dirtyMembers = append(dirtyMembers, idStr)

		ts := time.Now().UnixMilli()
		if b.CreateTime != nil {
			ts = b.CreateTime.UnixMilli()
		}
		pipe.ZAdd(ctx, constants.RedisBlogOutboxKey+strconv.FormatUint(b.UserID, 10), redis.Z{
			Score:  float64(ts),
			Member: idStr,
		})

		// Seed initial tb_blog_like truth row for pre-seeded blogs (life_mall.sql has liked=1 with no detail rows)
		if likeTableCount == 0 && b.Liked != nil && *b.Liked > 0 {
			seedLike := model.BlogLike{BlogID: b.ID, UserID: b.UserID}
			_ = s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&seedLike).Error
			pipe.ZAdd(ctx, constants.RedisBlogLikeKey+idStr, redis.Z{
				Score:  float64(ts),
				Member: strconv.FormatUint(b.UserID, 10),
			})
		}
	}
	_, _ = pipe.Exec(ctx)
	_ = s.bloom.AddBatch(ctx, constants.RedisBloomBlogKey, ids)

	if rankCount, err := s.rdb.ZCard(ctx, constants.RedisBlogHotRankKey).Result(); err == nil && rankCount == 0 && len(dirtyMembers) > 0 {
		_ = s.rdb.SAdd(ctx, constants.RedisBlogHotDirtyKey, dirtyMembers...).Err()
	}
}

func (s *blogService) isAuthorInfluencer(ctx context.Context, authorID uint64) bool {
	authorStr := strconv.FormatUint(authorID, 10)
	if isMember, err := s.rdb.SIsMember(ctx, constants.RedisInfluencerSetKey, authorStr).Result(); err == nil && isMember {
		return true
	}
	cnt, err := s.query.Follow.Where(s.query.Follow.FollowUserID.Eq(authorID)).Count()
	if err == nil && cnt >= int64(constants.InfluencerFanThreshold) {
		_ = s.rdb.SAdd(ctx, constants.RedisInfluencerSetKey, authorStr).Err()
		return true
	}
	return false
}

func (s *blogService) SaveBlog(ctx context.Context, blog *model.Blog) (uint64, error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return 0, v1.ErrCanNotGetUser
	}
	blog.UserID = *user.ID
	if blog.Liked == nil {
		zero := uint32(0)
		blog.Liked = &zero
	}
	if blog.Collected == nil {
		zero := uint32(0)
		blog.Collected = &zero
	}

	// 1. 保存探店笔记
	if err := s.query.Blog.Save(blog); err != nil {
		return 0, err
	}
	_ = s.bloom.Add(ctx, constants.RedisBloomBlogKey, blog.ID)

	nowMs := float64(time.Now().UnixMilli())
	blogIDStr := strconv.FormatUint(blog.ID, 10)
	authorIDStr := strconv.FormatUint(blog.UserID, 10)

	// 2. 始终写入作者发件箱 ZSet（支持后续涨粉切大V无缝补拉）并标记热榜脏集合
	pipe := s.rdb.Pipeline()
	pipe.ZAdd(ctx, constants.RedisBlogOutboxKey+authorIDStr, redis.Z{
		Score:  nowMs,
		Member: blogIDStr,
	})
	pipe.SAdd(ctx, constants.RedisBlogHotDirtyKey, blogIDStr)

	// 3. 推拉结合：大V 超阈值仅写发件箱（读时补拉）；普通作者写扩散推送至粉丝收件箱
	if !s.isAuthorInfluencer(ctx, blog.UserID) {
		follows, err := s.query.Follow.Where(s.query.Follow.FollowUserID.Eq(blog.UserID)).Find()
		if err != nil {
			return 0, err
		}
		for _, follow := range follows {
			fanKey := constants.RedisBlogFeedKey + strconv.FormatUint(follow.UserID, 10)
			pipe.ZAdd(ctx, fanKey, redis.Z{
				Score:  nowMs,
				Member: blogIDStr,
			})
		}
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return blog.ID, nil
}

func (s *blogService) LikeBlog(ctx context.Context, id uint64) error {
	return s.toggleInteraction(ctx, id, "like")
}

func (s *blogService) CollectBlog(ctx context.Context, id uint64) error {
	return s.toggleInteraction(ctx, id, "collect")
}

func (s *blogService) toggleInteraction(ctx context.Context, id uint64, kind string) error {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return v1.ErrCanNotGetUser
	}
	if exists, err := s.bloom.Contains(ctx, constants.RedisBloomBlogKey, id); err == nil && !exists {
		return v1.ErrBlogNotFound
	}

	idStr := strconv.FormatUint(id, 10)
	userIDStr := strconv.FormatUint(*user.ID, 10)
	nowMs := strconv.FormatInt(time.Now().UnixMilli(), 10)

	zsetKey := constants.RedisBlogLikeKey + idStr
	deltaKey := constants.RedisBlogLikeDeltaKey
	if kind == "collect" {
		zsetKey = constants.RedisBlogCollectKey + idStr
		deltaKey = constants.RedisBlogCollectDeltaKey
	}

	return toggleInteractionScript.Run(ctx, s.rdb, []string{
		zsetKey,
		deltaKey,
		constants.RedisBlogEventQueueKey,
		constants.RedisBlogHotDirtyKey,
	}, userIDStr, idStr, nowMs, kind).Err()
}

type interactionPair struct {
	kind   string
	blogID uint64
	userID uint64
}

// FlushInteractionWindow drains Redis delta buffers & events atomically, folds opposite operations in-window, and batch-writes to MySQL.
func (s *blogService) FlushInteractionWindow(ctx context.Context) error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	raw, err := flushInteractionScript.Run(ctx, s.rdb, []string{
		constants.RedisBlogLikeDeltaKey,
		constants.RedisBlogCollectDeltaKey,
		constants.RedisBlogEventQueueKey,
	}).Result()
	if err != nil {
		return err
	}
	arr, ok := raw.([]any)
	if !ok || len(arr) != 3 {
		return nil
	}

	likeDeltas := parseRedisHashSlice(arr[0])
	collectDeltas := parseRedisHashSlice(arr[1])
	eventList := parseRedisStringSlice(arr[2])

	if len(likeDeltas) == 0 && len(collectDeltas) == 0 && len(eventList) == 0 {
		return nil
	}

	// Fold latest user action per (kind, blogID, userID) within the window
	latestOp := make(map[interactionPair]int, len(eventList))
	for _, ev := range eventList {
		parts := strings.Split(ev, ":")
		if len(parts) < 4 {
			continue
		}
		bID, err1 := strconv.ParseUint(parts[1], 10, 64)
		uID, err2 := strconv.ParseUint(parts[2], 10, 64)
		op, err3 := strconv.Atoi(parts[3])
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		latestOp[interactionPair{kind: parts[0], blogID: bID, userID: uID}] = op
	}

	var (
		likeInserts    []model.BlogLike
		likeDeletes    [][2]uint64
		collectInserts []model.BlogCollect
		collectDeletes [][2]uint64
	)
	for pair, op := range latestOp {
		switch pair.kind {
		case "like":
			if op > 0 {
				likeInserts = append(likeInserts, model.BlogLike{BlogID: pair.blogID, UserID: pair.userID})
			} else if op < 0 {
				likeDeletes = append(likeDeletes, [2]uint64{pair.blogID, pair.userID})
			}
		case "collect":
			if op > 0 {
				collectInserts = append(collectInserts, model.BlogCollect{BlogID: pair.blogID, UserID: pair.userID})
			} else if op < 0 {
				collectDeletes = append(collectDeletes, [2]uint64{pair.blogID, pair.userID})
			}
		}
	}

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(likeInserts) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&likeInserts, 200).Error; err != nil {
				return err
			}
		}
		if len(likeDeletes) > 0 {
			if err := tx.Where("(blog_id, user_id) IN ?", likeDeletes).Delete(&model.BlogLike{}).Error; err != nil {
				return err
			}
		}
		if len(collectInserts) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&collectInserts, 200).Error; err != nil {
				return err
			}
		}
		if len(collectDeletes) > 0 {
			if err := tx.Where("(blog_id, user_id) IN ?", collectDeletes).Delete(&model.BlogCollect{}).Error; err != nil {
				return err
			}
		}

		for blogID, delta := range likeDeltas {
			if delta == 0 {
				continue
			}
			if err := tx.Exec("UPDATE tb_blog SET liked = GREATEST(0, CAST(IFNULL(liked, 0) AS SIGNED) + ?) WHERE id = ?", delta, blogID).Error; err != nil {
				return err
			}
		}
		for blogID, delta := range collectDeltas {
			if delta == 0 {
				continue
			}
			if err := tx.Exec("UPDATE tb_blog SET collected = GREATEST(0, CAST(IFNULL(collected, 0) AS SIGNED) + ?) WHERE id = ?", delta, blogID).Error; err != nil {
				return err
			}
		}
		return nil
	})

	if txErr != nil {
		// Restore deltas & events back to Redis on transient DB failure
		pipe := s.rdb.Pipeline()
		for blogID, d := range likeDeltas {
			if d != 0 {
				pipe.HIncrBy(context.Background(), constants.RedisBlogLikeDeltaKey, strconv.FormatUint(blogID, 10), d)
			}
		}
		for blogID, d := range collectDeltas {
			if d != 0 {
				pipe.HIncrBy(context.Background(), constants.RedisBlogCollectDeltaKey, strconv.FormatUint(blogID, 10), d)
			}
		}
		// Push failed events back to the HEAD in reverse order so chronological order (old -> new) is preserved.
		for i := len(eventList) - 1; i >= 0; i-- {
			pipe.LPush(context.Background(), constants.RedisBlogEventQueueKey, eventList[i])
		}
		_, _ = pipe.Exec(context.Background())
		return txErr
	}

	s.logger.Debug("flushed blog interaction window",
		zap.Int("events", len(eventList)),
		zap.Int("like_blogs", len(likeDeltas)),
		zap.Int("collect_blogs", len(collectDeltas)),
	)
	return nil
}

func computeHotScore(blog *model.Blog, now time.Time) float64 {
	var liked, collected, comments float64
	if blog.Liked != nil {
		liked = float64(*blog.Liked)
	}
	if blog.Collected != nil {
		collected = float64(*blog.Collected)
	}
	if blog.Comments != nil {
		comments = float64(*blog.Comments)
	}
	ageHours := 0.0
	if blog.CreateTime != nil {
		ageHours = math.Max(0, now.Sub(*blog.CreateTime).Hours())
	}
	weighted := hotWeightLike*liked + hotWeightCollect*collected + hotWeightComment*comments + hotBaseScore
	return weighted / math.Pow(ageHours+2.0, hotGravity)
}

// RecalcDirtyHotBlogs pops dirty blog IDs from blog:hot:dirty and batch-updates blog:hot:rank using time-decay scoring.
func (s *blogService) RecalcDirtyHotBlogs(ctx context.Context) error {
	dirtyStrs, err := s.rdb.SPopN(ctx, constants.RedisBlogHotDirtyKey, 200).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	if len(dirtyStrs) == 0 {
		return nil
	}

	ids := make([]uint64, 0, len(dirtyStrs))
	for _, sID := range dirtyStrs {
		if id, parseErr := strconv.ParseUint(sID, 10, 64); parseErr == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	blogs, err := s.query.Blog.Where(s.query.Blog.ID.In(ids...)).Find()
	if err != nil {
		// Re-queue dirty IDs on DB error
		members := make([]any, len(dirtyStrs))
		for i, v := range dirtyStrs {
			members[i] = v
		}
		_ = s.rdb.SAdd(context.Background(), constants.RedisBlogHotDirtyKey, members...).Err()
		return err
	}

	s.overlayBufferedDeltas(ctx, blogs)
	now := time.Now()
	pipe := s.rdb.Pipeline()
	for _, b := range blogs {
		pipe.ZAdd(ctx, constants.RedisBlogHotRankKey, redis.Z{
			Score:  computeHotScore(b, now),
			Member: strconv.FormatUint(b.ID, 10),
		})
	}
	_, err = pipe.Exec(ctx)
	return err
}

// MarkTopHotBlogsDirty periodically marks the current Top 200 leaderboard entries dirty so their time-decay updates even without new clicks.
func (s *blogService) MarkTopHotBlogsDirty(ctx context.Context) error {
	topIDs, err := s.rdb.ZRevRange(ctx, constants.RedisBlogHotRankKey, 0, 199).Result()
	if err != nil || len(topIDs) == 0 {
		return nil
	}
	members := make([]any, len(topIDs))
	for i, id := range topIDs {
		members[i] = id
	}
	return s.rdb.SAdd(ctx, constants.RedisBlogHotDirtyKey, members...).Err()
}

// ReconcileBlogInteractions uses MySQL detail tables as ground truth to repair derived statistics and Redis ZSet drift.
func (s *blogService) ReconcileBlogInteractions(ctx context.Context) error {
	if err := s.FlushInteractionWindow(ctx); err != nil {
		return err
	}

	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	blogs, err := s.query.Blog.Find()
	if err != nil || len(blogs) == 0 {
		return err
	}

	type countRow struct {
		BlogID uint64
		Cnt    uint32
	}
	var likeCounts, collectCounts []countRow
	if err := s.db.WithContext(ctx).Model(&model.BlogLike{}).
		Select("blog_id, COUNT(*) as cnt").Group("blog_id").Scan(&likeCounts).Error; err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Model(&model.BlogCollect{}).
		Select("blog_id, COUNT(*) as cnt").Group("blog_id").Scan(&collectCounts).Error; err != nil {
		return err
	}

	trueLikes := make(map[uint64]uint32, len(likeCounts))
	for _, r := range likeCounts {
		trueLikes[r.BlogID] = r.Cnt
	}
	trueCollects := make(map[uint64]uint32, len(collectCounts))
	for _, r := range collectCounts {
		trueCollects[r.BlogID] = r.Cnt
	}

	repaired := 0
	for _, b := range blogs {
		idStr := strconv.FormatUint(b.ID, 10)
		// Skip blogs that have in-flight buffered deltas in Redis to avoid wiping concurrent user clicks.
		hasLikeDelta, _ := s.rdb.HExists(ctx, constants.RedisBlogLikeDeltaKey, idStr).Result()
		hasCollectDelta, _ := s.rdb.HExists(ctx, constants.RedisBlogCollectDeltaKey, idStr).Result()
		if hasLikeDelta || hasCollectDelta {
			continue
		}
		wantLike := trueLikes[b.ID]
		wantCollect := trueCollects[b.ID]

		curLike := uint32(0)
		if b.Liked != nil {
			curLike = *b.Liked
		}
		curCollect := uint32(0)
		if b.Collected != nil {
			curCollect = *b.Collected
		}

		redisLikeCnt, _ := s.rdb.ZCard(ctx, constants.RedisBlogLikeKey+idStr).Result()
		redisCollectCnt, _ := s.rdb.ZCard(ctx, constants.RedisBlogCollectKey+idStr).Result()

		dbDrifted := curLike != wantLike || curCollect != wantCollect
		redisLikeDrifted := redisLikeCnt != int64(wantLike)
		redisCollectDrifted := redisCollectCnt != int64(wantCollect)

		if !dbDrifted && !redisLikeDrifted && !redisCollectDrifted {
			continue
		}

		if dbDrifted {
			_ = s.db.WithContext(ctx).Model(&model.Blog{}).Where("id = ?", b.ID).Updates(map[string]any{
				"liked":     wantLike,
				"collected": wantCollect,
			}).Error
		}
		if redisLikeDrifted {
			var rows []model.BlogLike
			if err := s.db.WithContext(ctx).Where("blog_id = ?", b.ID).Find(&rows).Error; err == nil {
				zKey := constants.RedisBlogLikeKey + idStr
				pipe := s.rdb.Pipeline()
				pipe.Del(ctx, zKey)
				for _, r := range rows {
					pipe.ZAdd(ctx, zKey, redis.Z{
						Score:  float64(r.CreateTime.UnixMilli()),
						Member: strconv.FormatUint(r.UserID, 10),
					})
				}
				_, _ = pipe.Exec(ctx)
			}
		}
		if redisCollectDrifted {
			var rows []model.BlogCollect
			if err := s.db.WithContext(ctx).Where("blog_id = ?", b.ID).Find(&rows).Error; err == nil {
				zKey := constants.RedisBlogCollectKey + idStr
				pipe := s.rdb.Pipeline()
				pipe.Del(ctx, zKey)
				for _, r := range rows {
					pipe.ZAdd(ctx, zKey, redis.Z{
						Score:  float64(r.CreateTime.UnixMilli()),
						Member: strconv.FormatUint(r.UserID, 10),
					})
				}
				_, _ = pipe.Exec(ctx)
			}
		}
		_ = s.rdb.SAdd(ctx, constants.RedisBlogHotDirtyKey, idStr).Err()
		repaired++
	}

	if repaired > 0 {
		s.logger.Info("reconciled blog interaction drift from MySQL truth", zap.Int("repaired_blogs", repaired))
	}
	return nil
}

func (s *blogService) overlayBufferedDeltas(ctx context.Context, blogs []*model.Blog) {
	if len(blogs) == 0 {
		return
	}
	fields := make([]string, len(blogs))
	for i, b := range blogs {
		fields[i] = strconv.FormatUint(b.ID, 10)
	}
	pipe := s.rdb.Pipeline()
	likeCmd := pipe.HMGet(ctx, constants.RedisBlogLikeDeltaKey, fields...)
	collectCmd := pipe.HMGet(ctx, constants.RedisBlogCollectDeltaKey, fields...)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return
	}
	likeVals := likeCmd.Val()
	collectVals := collectCmd.Val()

	for i, b := range blogs {
		baseLike := int64(0)
		if b.Liked != nil {
			baseLike = int64(*b.Liked)
		}
		if i < len(likeVals) && likeVals[i] != nil {
			if dStr, ok := likeVals[i].(string); ok {
				if d, parseErr := strconv.ParseInt(dStr, 10, 64); parseErr == nil {
					baseLike += d
				}
			}
		}
		if baseLike < 0 {
			baseLike = 0
		}
		uLike := uint32(baseLike)
		b.Liked = &uLike

		baseCollect := int64(0)
		if b.Collected != nil {
			baseCollect = int64(*b.Collected)
		}
		if i < len(collectVals) && collectVals[i] != nil {
			if dStr, ok := collectVals[i].(string); ok {
				if d, parseErr := strconv.ParseInt(dStr, 10, 64); parseErr == nil {
					baseCollect += d
				}
			}
		}
		if baseCollect < 0 {
			baseCollect = 0
		}
		uCollect := uint32(baseCollect)
		b.Collected = &uCollect
	}
}

func (s *blogService) enrichBlogs(ctx context.Context, blogs []*model.Blog) error {
	if len(blogs) == 0 {
		return nil
	}
	s.overlayBufferedDeltas(ctx, blogs)
	for _, blog := range blogs {
		if err := s.queryBlogUser(blog); err != nil {
			return err
		}
		if err := s.fillUserInteractionState(ctx, blog); err != nil {
			return err
		}
	}
	return nil
}

func (s *blogService) QueryMyBlog(ctx context.Context, current int) ([]*model.Blog, error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return nil, v1.ErrCanNotGetUser
	}
	if current < 1 {
		current = 1
	}
	offset := (current - 1) * constants.MaxPageSize
	result, _, err := s.query.Blog.
		Where(s.query.Blog.UserID.Eq(*user.ID)).
		FindByPage(offset, constants.MaxPageSize)
	if err != nil {
		return nil, err
	}
	s.overlayBufferedDeltas(ctx, result)
	return result, nil
}

func (s *blogService) QueryHotBlog(ctx context.Context, current int) ([]*model.Blog, error) {
	if current < 1 {
		current = 1
	}
	start := int64((current - 1) * constants.MaxPageSize)
	stop := start + int64(constants.MaxPageSize) - 1

	idStrs, err := s.rdb.ZRevRange(ctx, constants.RedisBlogHotRankKey, start, stop).Result()
	if err == nil && len(idStrs) > 0 {
		ids := make([]uint64, 0, len(idStrs))
		for _, idStr := range idStrs {
			if id, parseErr := strconv.ParseUint(idStr, 10, 64); parseErr == nil {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			blogs, dbErr := s.query.Blog.Where(s.query.Blog.ID.In(ids...)).Order(s.query.Blog.ID.Field(ids...)).Find()
			if dbErr != nil {
				return nil, dbErr
			}
			if err := s.enrichBlogs(ctx, blogs); err != nil {
				return nil, err
			}
			return blogs, nil
		}
	}

	// Fallback to DB only when hot rank ZSet is not initialized yet; if populated, empty slice means past last page.
	if rankCount, zErr := s.rdb.ZCard(ctx, constants.RedisBlogHotRankKey).Result(); zErr == nil && rankCount > 0 {
		return []*model.Blog{}, nil
	}
	offset := (current - 1) * constants.MaxPageSize
	result, _, err := s.query.Blog.
		Order(s.query.Blog.Liked.Desc()).
		FindByPage(offset, constants.MaxPageSize)
	if err != nil {
		return nil, err
	}
	if err := s.enrichBlogs(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *blogService) QueryBlogById(ctx context.Context, id uint64) (*model.Blog, error) {
	// 布隆过滤器防穿透拦截
	if exists, err := s.bloom.Contains(ctx, constants.RedisBloomBlogKey, id); err == nil && !exists {
		return nil, v1.ErrBlogNotFound
	}
	blog, err := s.query.Blog.Where(s.query.Blog.ID.Eq(id)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, v1.ErrBlogNotFound
	} else if err != nil {
		return nil, err
	}
	if err := s.enrichBlogs(ctx, []*model.Blog{blog}); err != nil {
		return nil, err
	}
	return blog, nil
}

func (s *blogService) queryBlogUser(blog *model.Blog) error {
	user, err := s.query.User.Where(s.query.User.ID.Eq(blog.UserID)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	blog.Name = user.NickName
	blog.Icon = user.Icon
	return nil
}

func (s *blogService) fillUserInteractionState(ctx context.Context, blog *model.Blog) error {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return nil
	}
	userIDStr := strconv.FormatUint(*user.ID, 10)
	blogIDStr := strconv.FormatUint(blog.ID, 10)

	pipe := s.rdb.Pipeline()
	likeScoreCmd := pipe.ZScore(ctx, constants.RedisBlogLikeKey+blogIDStr, userIDStr)
	collectScoreCmd := pipe.ZScore(ctx, constants.RedisBlogCollectKey+blogIDStr, userIDStr)
	_, err := pipe.Exec(ctx)
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}

	_, likeErr := likeScoreCmd.Result()
	blog.IsLike = likeErr == nil
	_, collectErr := collectScoreCmd.Result()
	blog.IsCollect = collectErr == nil
	return nil
}

func (s *blogService) QueryBlogLikes(ctx context.Context, id uint64) ([]*v1.SimpleUser, error) {
	key := constants.RedisBlogLikeKey + strconv.FormatUint(id, 10)
	top5, err := s.rdb.ZRange(ctx, key, 0, 4).Result()
	if errors.Is(err, redis.Nil) || len(top5) == 0 {
		return []*v1.SimpleUser{}, nil
	} else if err != nil {
		return nil, err
	}
	ids := make([]uint64, 0, len(top5))
	for _, idStr := range top5 {
		if uid, parseErr := strconv.ParseUint(idStr, 10, 64); parseErr == nil {
			ids = append(ids, uid)
		}
	}
	if len(ids) == 0 {
		return []*v1.SimpleUser{}, nil
	}
	result, err := s.query.User.Where(s.query.User.ID.In(ids...)).Order(s.query.User.ID.Field(ids...)).Find()
	if err != nil {
		return nil, err
	}
	users := make([]*v1.SimpleUser, len(result))
	for i, u := range result {
		users[i] = &v1.SimpleUser{
			ID:       &u.ID,
			NickName: u.NickName,
			Icon:     u.Icon,
		}
	}
	return users, nil
}

func (s *blogService) QueryBlogByUserID(ctx context.Context, id uint64, current int) ([]*model.Blog, error) {
	if current < 1 {
		current = 1
	}
	offset := (current - 1) * constants.MaxPageSize
	result, _, err := s.query.Blog.Where(s.query.Blog.UserID.Eq(id)).FindByPage(offset, constants.MaxPageSize)
	if err != nil {
		return nil, err
	}
	s.overlayBufferedDeltas(ctx, result)
	return result, nil
}

// QueryBlogByShopID 查询商户关联的探店笔记（按创建时间倒序），并复用 enrichBlogs 补全作者与互动态。
func (s *blogService) QueryBlogByShopID(ctx context.Context, shopID int64, current int) ([]*model.Blog, error) {
	if current < 1 {
		current = 1
	}
	offset := (current - 1) * constants.MaxPageSize
	blogs, _, err := s.query.Blog.
		Where(s.query.Blog.ShopID.Eq(shopID)).
		Order(s.query.Blog.CreateTime.Desc(), s.query.Blog.ID.Desc()).
		FindByPage(offset, constants.MaxPageSize)
	if err != nil {
		return nil, err
	}
	if err := s.enrichBlogs(ctx, blogs); err != nil {
		return nil, err
	}
	return blogs, nil
}

// QueryBlogOfFollow reads user's personal inbox + followed influencers' outboxes via K-way priority queue merge and composite cursor.
func (s *blogService) QueryBlogOfFollow(ctx context.Context, max int64, offset int, cursorID uint64) (*v1.ScrollResult[model.Blog], error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return nil, v1.ErrCanNotGetUser
	}
	userIDStr := strconv.FormatUint(*user.ID, 10)
	inboxKey := constants.RedisBlogFeedKey + userIDStr
	followKey := constants.RedisFollowKey + userIDStr

	// Ensure Redis follow set is warmed if empty
	if exist, err := s.rdb.Exists(ctx, followKey).Result(); err == nil && exist == 0 {
		if follows, dbErr := s.query.Follow.Where(s.query.Follow.UserID.Eq(*user.ID)).Find(); dbErr == nil && len(follows) > 0 {
			members := make([]any, 0, len(follows))
			for _, f := range follows {
				members = append(members, strconv.FormatUint(f.FollowUserID, 10))
			}
			_ = s.rdb.SAdd(ctx, followKey, members...).Err()
		}
	}

	// Find followed influencers via SINTER(follows:<uid>, feed:influencers)
	followedInfluencers, err := s.rdb.SInter(ctx, followKey, constants.RedisInfluencerSetKey).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}

	fetchWindow := int64(feedPageSize + offset + 4)
	maxStr := strconv.FormatInt(max, 10)

	pipe := s.rdb.Pipeline()
	zCmds := make([]*redis.ZSliceCmd, 0, 1+len(followedInfluencers))
	zCmds = append(zCmds, pipe.ZRevRangeByScoreWithScores(ctx, inboxKey, &redis.ZRangeBy{
		Min:   "0",
		Max:   maxStr,
		Count: fetchWindow,
	}))
	for _, infID := range followedInfluencers {
		zCmds = append(zCmds, pipe.ZRevRangeByScoreWithScores(ctx, constants.RedisBlogOutboxKey+infID, &redis.ZRangeBy{
			Min:   "0",
			Max:   maxStr,
			Count: fetchWindow,
		}))
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}

	streams := make([][]feed_merge.Entry, 0, len(zCmds))
	for _, cmd := range zCmds {
		zs, cmdErr := cmd.Result()
		if cmdErr != nil || len(zs) == 0 {
			continue
		}
		entries := make([]feed_merge.Entry, 0, len(zs))
		for _, z := range zs {
			mStr, ok := z.Member.(string)
			if !ok {
				continue
			}
			bID, parseErr := strconv.ParseUint(mStr, 10, 64)
			if parseErr != nil {
				continue
			}
			entries = append(entries, feed_merge.Entry{
				BlogID:    bID,
				Timestamp: int64(z.Score),
			})
		}
		if len(entries) > 0 {
			streams = append(streams, entries)
		}
	}

	merged, minTime, nextOffset, lastID := feed_merge.MergeKStreams(streams, feed_merge.Cursor{
		MaxTime: max,
		LastID:  cursorID,
		Offset:  offset,
	}, feedPageSize)
	if len(merged) == 0 {
		return nil, nil
	}

	ids := make([]uint64, len(merged))
	for i, e := range merged {
		ids[i] = e.BlogID
	}

	blogs, err := s.query.Blog.Where(s.query.Blog.ID.In(ids...)).Order(s.query.Blog.ID.Field(ids...)).Find()
	if err != nil {
		return nil, err
	}
	if err := s.enrichBlogs(ctx, blogs); err != nil {
		return nil, err
	}

	return &v1.ScrollResult[model.Blog]{
		List:    blogs,
		Offset:  nextOffset,
		MinTime: minTime,
		LastID:  lastID,
	}, nil
}

func parseRedisHashSlice(val any) map[uint64]int64 {
	res := make(map[uint64]int64)
	items, ok := val.([]any)
	if !ok {
		return res
	}
	for i := 0; i+1 < len(items); i += 2 {
		kStr, ok1 := items[i].(string)
		vStr, ok2 := items[i+1].(string)
		if !ok1 || !ok2 {
			continue
		}
		id, err1 := strconv.ParseUint(kStr, 10, 64)
		delta, err2 := strconv.ParseInt(vStr, 10, 64)
		if err1 == nil && err2 == nil {
			res[id] = delta
		}
	}
	return res
}

func parseRedisStringSlice(val any) []string {
	items, ok := val.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
