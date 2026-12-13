-- Atomically cut and drain buffered deltas and interaction events for batch DB write-behind.
-- KEYS[1]: blog:delta:liked
-- KEYS[2]: blog:delta:collected
-- KEYS[3]: blog:events:interaction

--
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
