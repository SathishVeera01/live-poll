package auth

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const window = 5 * time.Minute
const attempts = 10

// One operation ensures a crash cannot leave an immortal counter.
var counter = redis.NewScript(`
local n=redis.call("INCR", KEYS[1])
if n==1 then redis.call("EXPIRE",KEYS[1],ARGV[1]) end
if n>tonumber(ARGV[2]) then return math.max(1, redis.call("TTL",KEYS[1])) end
return 0`)

type bucket struct {
	end   time.Time
	count int
}
type limiter struct {
	mu      sync.Mutex
	buckets map[string]bucket
}

// Local counters provide bounded protection if Redis is offline.
func (l *limiter) fallback(ip string, now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = make(map[string]bucket)
	}
	b := l.buckets[ip]
	if !now.Before(b.end) {
		if len(l.buckets) >= 4096 {
			for k, v := range l.buckets {
				if !now.Before(v.end) {
					delete(l.buckets, k)
				}
			}
			if len(l.buckets) >= 4096 {
				return 5
			}
		}
		b = bucket{end: now.Add(window)}
	}
	if b.count >= attempts {
		return int(math.Ceil(b.end.Sub(now).Seconds()))
	}
	b.count++
	l.buckets[ip] = b
	return 0
}

func (a *API) retryAfter(ctx context.Context, ip string) int {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	n, err := counter.Run(ctx, a.stores.Redis, []string{"guvi:auth:" + ip}, int(window.Seconds()), attempts).Int()
	if err != nil {
		return a.limit.fallback(ip, time.Now())
	}
	return n
}
