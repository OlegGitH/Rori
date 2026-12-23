package providercontrol

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/OlegGitH/Rori/internal/redisconfig"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type BackpressureError struct {
	Reason string
	Delay  time.Duration
}

func (e *BackpressureError) Error() string             { return "provider backpressure: " + e.Reason }
func (e *BackpressureError) Temporary() bool           { return true }
func (e *BackpressureError) RetryAfter() time.Duration { return e.Delay }

type Lease interface {
	Release(context.Context)
	Record(context.Context, bool)
}
type Control interface {
	Acquire(context.Context, string, string, string, string) (Lease, error)
}

type RedisControl struct {
	client                         *redis.Client
	organizationLimit, globalLimit int
	leaseTTL                       time.Duration
}

func New(redisURL string, organizationLimit, globalLimit int) (*RedisControl, error) {
	options, err := redisconfig.FromEnvironment(redisURL)
	if err != nil {
		return nil, err
	}
	if organizationLimit <= 0 || globalLimit <= 0 {
		return nil, errors.New("provider limits must be positive")
	}
	return &RedisControl{client: redis.NewClient(options), organizationLimit: organizationLimit, globalLimit: globalLimit, leaseTTL: 4 * time.Minute}, nil
}
func (c *RedisControl) Close() error                   { return c.client.Close() }
func (c *RedisControl) Ping(ctx context.Context) error { return c.client.Ping(ctx).Err() }

var acquireScript = redis.NewScript(`
local now=tonumber(ARGV[1]); local expires=tonumber(ARGV[2]); local token=ARGV[3]; local orglimit=tonumber(ARGV[4]); local globallimit=tonumber(ARGV[5])
redis.call('ZREMRANGEBYSCORE',KEYS[1],0,now); redis.call('ZREMRANGEBYSCORE',KEYS[2],0,now)
if redis.call('ZCARD',KEYS[1])>=orglimit or redis.call('ZCARD',KEYS[2])>=globallimit then
 local first=redis.call('ZRANGE',KEYS[2],0,0,'WITHSCORES'); local retry=1000; if #first==2 then retry=math.max(100,tonumber(first[2])-now) end; return {0,retry}
end
if #KEYS==4 then
 redis.call('ZREMRANGEBYSCORE',KEYS[3],0,now)
 if redis.call('ZCARD',KEYS[3])>=1 then return {0,1000} end
 local ttl=redis.call('PTTL',KEYS[4]); if ttl>0 then return {0,ttl} end
 redis.call('ZADD',KEYS[3],expires,token);redis.call('PEXPIRE',KEYS[3],expires-now)
 redis.call('SET',KEYS[4],'1','PX',13000)
end
redis.call('ZADD',KEYS[1],expires,token);redis.call('ZADD',KEYS[2],expires,token);redis.call('PEXPIRE',KEYS[1],expires-now);redis.call('PEXPIRE',KEYS[2],expires-now);return {1,0}
`)

func (c *RedisControl) Acquire(ctx context.Context, organization, credential, provider, model string) (Lease, error) {
	if organization == "" || credential == "" || provider == "" || model == "" {
		return nil, errors.New("provider lease identity is required")
	}
	circuitKey := "jarvis:provider:circuit:" + provider + ":" + model
	if delay, err := c.circuitDelay(ctx, circuitKey); err != nil {
		return nil, err
	} else if delay > 0 {
		return nil, &BackpressureError{Reason: "circuit open", Delay: delay}
	}
	token := credential + ":" + provider + ":" + model + ":" + uuid.NewString()
	now := time.Now().UnixMilli()
	keys := []string{"jarvis:provider:lease:org:" + organization, "jarvis:provider:lease:global"}
	if provider == "apinex" {
		// One in-flight call per tenant credential and 13s between durable starts,
		// shared across all APINex model routes. Redis waiting precedes BeginAttempt.
		prefix := "jarvis:provider:apinex:" + organization + ":" + credential
		keys = append(keys, prefix+":lease", prefix+":pace")
	}
	result, err := acquireScript.Run(ctx, c.client, keys, now, now+c.leaseTTL.Milliseconds(), token, c.organizationLimit, c.globalLimit).Int64Slice()
	if err != nil {
		return nil, fmt.Errorf("provider lease unavailable: %w", err)
	}
	if len(result) != 2 || result[0] != 1 {
		delay := time.Second
		if len(result) == 2 && result[1] > 0 {
			delay = time.Duration(result[1]) * time.Millisecond
		}
		return nil, &BackpressureError{Reason: "provider concurrency or pacing limit", Delay: delay}
	}
	return &redisLease{control: c, token: token, keys: keys, circuitKey: circuitKey}, nil
}
func (c *RedisControl) circuitDelay(ctx context.Context, key string) (time.Duration, error) {
	value, err := c.client.Get(ctx, key+":open").Result()
	if errors.Is(err, redis.Nil) {
		state, stateErr := c.client.Get(ctx, key+":state").Result()
		if stateErr == nil && state == "open" {
			probe, probeErr := c.client.SetNX(ctx, key+":probe", "1", time.Minute).Result()
			if probeErr != nil {
				return 0, probeErr
			}
			if !probe {
				return time.Minute, nil
			}
		}
		if stateErr != nil && !errors.Is(stateErr, redis.Nil) {
			return 0, stateErr
		}
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	until, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, err
	}
	delay := time.Until(time.UnixMilli(until))
	if delay <= 0 {
		return 0, nil
	}
	return delay, nil
}

type redisLease struct {
	control    *RedisControl
	token      string
	keys       []string
	circuitKey string
}

var releaseScript = redis.NewScript(`
for i=1,math.min(#KEYS,3) do redis.call('ZREM',KEYS[i],ARGV[1]) end
if #KEYS==4 then redis.call('SET',KEYS[4],'1','PX',13000) end
return 1
`)

func (l *redisLease) Release(ctx context.Context) {
	// Extending pacing after completion also covers delays between admission
	// and the HTTP call. Release and pacing are atomic across workers.
	_, _ = releaseScript.Run(ctx, l.control.client, l.keys, l.token).Result()
}
func (l *redisLease) Record(ctx context.Context, transient bool) {
	if !transient {
		l.control.client.Del(ctx, l.circuitKey+":fail", l.circuitKey+":open", l.circuitKey+":probe", l.circuitKey+":state")
		return
	}
	now := time.Now()
	key := l.circuitKey + ":fail"
	pipe := l.control.client.TxPipeline()
	pipe.ZRemRangeByScore(ctx, key, "0", strconv.FormatInt(now.Add(-time.Minute).UnixMilli(), 10))
	pipe.ZAdd(ctx, key, redis.Z{Score: float64(now.UnixMilli()), Member: uuid.NewString()})
	count := pipe.ZCard(ctx, key)
	pipe.Expire(ctx, key, time.Minute)
	if _, err := pipe.Exec(ctx); err == nil && count.Val() >= 5 {
		until := now.Add(time.Minute).UnixMilli()
		l.control.client.Set(ctx, l.circuitKey+":open", strconv.FormatInt(until, 10), time.Minute)
		l.control.client.Set(ctx, l.circuitKey+":state", "open", 2*time.Minute)
		l.control.client.Del(ctx, l.circuitKey+":probe")
	}
}
