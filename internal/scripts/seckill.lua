-- 1. 参数列表
local voucherId = ARGV[1]
local userId = ARGV[2]

-- 2. 数据 key
local stockKey = 'seckill:stock:' .. voucherId
local orderKey = 'seckill:order:' .. voucherId

-- 3. 脚本业务（原子扣减库存并校验一人一单，消息投递交由本地事务 Outbox + RabbitMQ）
local stock = tonumber(redis.call('get', stockKey))
if (not stock or stock <= 0) then
    return 1
end
if redis.call('sismember', orderKey, userId) == 1 then
    return 2
end
redis.call('decr', stockKey)
redis.call('sadd', orderKey, userId)
return 0
