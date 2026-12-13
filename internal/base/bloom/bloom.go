package bloom

import (
	"context"
	"encoding/binary"
	"github.com/redis/go-redis/v9"
	"hash/fnv"
)
// Bloom Filter 的实现，使用 Redis 作为存储后端，并采用 Kirsch-Mitzenmacher 双哈希方法来计算哈希值。
const (
	defaultBitSize   uint64 = 1 << 20 // 1,048,576 bits (128 KB per filter)
	defaultHashCount uint64 = 4
)

// Filter implements a distributed Redis-backed Bloom Filter using Kirsch-Mitzenmacher double hashing.
type Filter struct {
	rdb       *redis.Client
	bitSize   uint64
	hashCount uint64
}
//
func NewFilter(rdb *redis.Client) *Filter {
	return &Filter{
		rdb:       rdb,
		bitSize:   defaultBitSize,
		hashCount: defaultHashCount,
	}
}
//
func (f *Filter) locations(id uint64) []int64 {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], id)

	h1Hasher := fnv.New64a()
	_, _ = h1Hasher.Write(buf[:])
	h1 := h1Hasher.Sum64()

	h2Hasher := fnv.New64()
	_, _ = h2Hasher.Write(buf[:])
	h2 := h2Hasher.Sum64()
	if h2 == 0 {
		h2 = 0x9e3779b97f4a7c15
	}

	locs := make([]int64, f.hashCount)
	for i := uint64(0); i < f.hashCount; i++ {
		locs[i] = int64((h1 + i*h2) % f.bitSize)
	}
	return locs
}

func (f *Filter) Add(ctx context.Context, key string, id uint64) error {
	pipe := f.rdb.Pipeline()
	for _, offset := range f.locations(id) {
		pipe.SetBit(ctx, key, offset, 1)
	}
	_, err := pipe.Exec(ctx)
	return err
}
// AddBatch adds multiple IDs to the Bloom Filter in a single batch operation.
func (f *Filter) AddBatch(ctx context.Context, key string, ids []uint64) error {
	if len(ids) == 0 {
		return nil
	}
	pipe := f.rdb.Pipeline()
	for _, id := range ids {
		for _, offset := range f.locations(id) {
			pipe.SetBit(ctx, key, offset, 1)
		}
	}
	_, err := pipe.Exec(ctx)
	return err
}
//
func (f *Filter) Contains(ctx context.Context, key string, id uint64) (bool, error) {
	locs := f.locations(id)
	pipe := f.rdb.Pipeline()
	cmds := make([]*redis.IntCmd, len(locs))
	for i, offset := range locs {
		cmds[i] = pipe.GetBit(ctx, key, offset)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return false, err
	}
	for _, cmd := range cmds {
		if cmd.Val() == 0 {
			return false, nil
		}
	}
	return true, nil
}
