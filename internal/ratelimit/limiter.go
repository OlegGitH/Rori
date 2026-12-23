package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/OlegGitH/Rori/internal/redisconfig"

	"github.com/redis/go-redis/v9"
)

var ErrUnavailable = errors.New("distributed rate limiter unavailable")

type Policy struct {
	Name         string
	Limit        int
	Window       time.Duration
	FailOpenRead bool
}

type Result struct {
	Allowed    bool
	Limit      int
	Remaining  int
	Reset      time.Time
	RetryAfter time.Duration
	Fallback   bool
}

type Limiter interface {
	Allow(context.Context, string, Policy) (Result, error)
}

type RedisLimiter struct {
	client   *redis.Client
	fallback *memoryLimiter
}

func NewRedis(url string) (*RedisLimiter, error) {
	options, err := redisconfig.FromEnvironment(url)
	if err != nil {
		return nil, fmt.Errorf("parse Redis URL: %w", err)
	}
	return &RedisLimiter{client: redis.NewClient(options), fallback: newMemoryLimiter()}, nil
}
func (l *RedisLimiter) Close() error                   { return l.client.Close() }
func (l *RedisLimiter) Ping(ctx context.Context) error { return l.client.Ping(ctx).Err() }

var tokenBucket = redis.NewScript(`
local now=tonumber(ARGV[1]); local capacity=tonumber(ARGV[2]); local window=tonumber(ARGV[3]); local cost=tonumber(ARGV[4])
local values=redis.call('HMGET',KEYS[1],'tokens','updated')
local tokens=tonumber(values[1]); local updated=tonumber(values[2])
if tokens == nil then tokens=capacity; updated=now end
local elapsed=math.max(0,now-updated)
tokens=math.min(capacity,tokens+(elapsed*capacity/window))
local allowed=0
if tokens >= cost then tokens=tokens-cost; allowed=1 end
redis.call('HSET',KEYS[1],'tokens',tokens,'updated',now)
redis.call('PEXPIRE',KEYS[1],math.ceil(window*2))
local remaining=math.floor(tokens)
local retry=0
if allowed == 0 then retry=math.ceil((cost-tokens)*window/capacity) end
local reset=math.ceil((capacity-tokens)*window/capacity)
return {allowed,remaining,retry,reset}
`)

func (l *RedisLimiter) Allow(ctx context.Context, key string, policy Policy) (Result, error) {
	if policy.Limit <= 0 || policy.Window <= 0 || key == "" {
		return Result{}, errors.New("invalid rate limit policy")
	}
	now := time.Now().UTC()
	values, err := tokenBucket.Run(ctx, l.client, []string{"jarvis:limit:" + policy.Name + ":" + key}, now.UnixMilli(), policy.Limit, policy.Window.Milliseconds(), 1).Int64Slice()
	if err != nil {
		if policy.FailOpenRead {
			result, fallbackErr := l.fallback.Allow(ctx, key, Policy{Name: policy.Name, Limit: max(1, policy.Limit/4), Window: policy.Window})
			result.Fallback = true
			return result, fallbackErr
		}
		return Result{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if len(values) != 4 {
		return Result{}, ErrUnavailable
	}
	result := Result{Allowed: values[0] == 1, Limit: policy.Limit, Remaining: int(values[1]),
		RetryAfter: time.Duration(values[2]) * time.Millisecond, Reset: now.Add(time.Duration(values[3]) * time.Millisecond)}
	if !result.Allowed && result.RetryAfter < time.Second {
		result.RetryAfter = time.Second
	}
	return result, nil
}

type memoryEntry struct {
	tokens  float64
	updated time.Time
}
type memoryLimiter struct {
	mu      sync.Mutex
	entries map[string]memoryEntry
}

func newMemoryLimiter() *memoryLimiter { return &memoryLimiter{entries: map[string]memoryEntry{}} }
func (l *memoryLimiter) Allow(_ context.Context, key string, policy Policy) (Result, error) {
	now := time.Now().UTC()
	bucketKey := policy.Name + ":" + key
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entries[bucketKey]
	if !ok {
		entry = memoryEntry{tokens: float64(policy.Limit), updated: now}
	}
	entry.tokens = math.Min(float64(policy.Limit), entry.tokens+now.Sub(entry.updated).Seconds()*float64(policy.Limit)/policy.Window.Seconds())
	entry.updated = now
	allowed := entry.tokens >= 1
	if allowed {
		entry.tokens--
	}
	l.entries[bucketKey] = entry
	retry := time.Duration(0)
	if !allowed {
		retry = time.Duration(math.Ceil((1-entry.tokens)*policy.Window.Seconds()/float64(policy.Limit))) * time.Second
	}
	resetSeconds := math.Ceil((float64(policy.Limit) - entry.tokens) * policy.Window.Seconds() / float64(policy.Limit))
	return Result{Allowed: allowed, Limit: policy.Limit, Remaining: int(entry.tokens), RetryAfter: retry, Reset: now.Add(time.Duration(resetSeconds) * time.Second)}, nil
}

func Headers(result Result) map[string]string {
	retry := int(math.Ceil(result.RetryAfter.Seconds()))
	if retry < 0 {
		retry = 0
	}
	return map[string]string{"RateLimit-Limit": strconv.Itoa(result.Limit), "RateLimit-Remaining": strconv.Itoa(max(0, result.Remaining)),
		"RateLimit-Reset": strconv.FormatInt(result.Reset.Unix(), 10), "Retry-After": strconv.Itoa(retry)}
}
