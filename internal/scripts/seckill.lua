-- 秒杀原子闸门脚本（KEYS 显式传参，配合 Hash Tag 兼容 Redis Cluster）
-- KEYS[1]: seckill:stock:{voucherId}
-- KEYS[2]: seckill:order:{voucherId}
-- ARGV[1]: userId
-- 返回值: 0 成功预扣 | 1 库存不足 | 2 重复下单（一人一单）

local stock = tonumber(redis.call('GET', KEYS[1]))
if (not stock or stock <= 0) then
    return 1
end
if redis.call('SISMEMBER', KEYS[2], ARGV[1]) == 1 then
    return 2
end
redis.call('DECR', KEYS[1])
redis.call('SADD', KEYS[2], ARGV[1])
return 0
