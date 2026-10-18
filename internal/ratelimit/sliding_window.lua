-- Exact sliding window over every key in one atomic call (D-10).
-- KEYS: one ZSET per limit. ARGV[1] = now (ms, gateway clock), ARGV[2] = window (ms),
-- ARGV[3] = member for this request, ARGV[3 + i] = limit of KEYS[i].
-- Returns {allowed, count_1, oldest_1, count_2, oldest_2, ...}; count includes this request when allowed.
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local allowed = 1
local out = {}
for i, key in ipairs(KEYS) do
  redis.call('ZREMRANGEBYSCORE', key, '-inf', now - window)
  local count = redis.call('ZCARD', key)
  local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
  out[2 * i] = count
  out[2 * i + 1] = tonumber(oldest[2]) or now
  if count >= tonumber(ARGV[3 + i]) then
    allowed = 0
  end
end
if allowed == 1 then
  for i, key in ipairs(KEYS) do
    redis.call('ZADD', key, now, ARGV[3])
    redis.call('PEXPIRE', key, window)
    out[2 * i] = out[2 * i] + 1
  end
end
out[1] = allowed
return out
