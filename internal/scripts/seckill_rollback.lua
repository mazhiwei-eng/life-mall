-- 预留单超时/异常补偿脚本：仅当用户在已购集合中时原子移除资格并回补库存（天然幂等）
-- ARGV[1]: voucherId
-- ARGV[2]: userId

local stockKey = 'seckill:stock:' .. ARGV[1]
local orderKey = 'seckill:order:' .. ARGV[1]

if redis.call('sismember', orderKey, ARGV[2]) == 1 then
    redis.call('srem', orderKey, ARGV[2])
    redis.call('incr', stockKey)
    return 1
end
return 0
