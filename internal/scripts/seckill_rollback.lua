-- 秒杀幂等回滚脚本：仅当用户在已购集合中时原子移除资格并回补库存（天然幂等）
-- KEYS[1]: seckill:stock:{voucherId}
-- KEYS[2]: seckill:order:{voucherId}
-- ARGV[1]: userId

if redis.call('SISMEMBER', KEYS[2], ARGV[1]) == 1 then
    redis.call('SREM', KEYS[2], ARGV[1])
    redis.call('INCR', KEYS[1])
    return 1
end
return 0
