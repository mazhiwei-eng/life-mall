-- KEYS[1]: interaction ZSet (blog:liked:<blogId> or blog:collected:<blogId>)
-- KEYS[2]: delta Hash (blog:delta:liked or blog:delta:collected)
-- KEYS[3]: interaction event list (blog:events:interaction)
-- KEYS[4]: hot rank dirty Set (blog:hot:dirty)
-- ARGV[1]: userId
-- ARGV[2]: blogId
-- ARGV[3]: nowMs
-- ARGV[4]: kind ("like" or "collect")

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
