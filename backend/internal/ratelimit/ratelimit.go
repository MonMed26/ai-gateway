// Package ratelimit provides a simple Redis-backed token bucket / sliding window
// implementation used by the gateway middleware.
package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ai-gateway/backend/internal/gateway"
	"github.com/ai-gateway/backend/internal/httpx"
)

// FixedWindowMiddleware enforces N requests per `window` per API key, using
// Redis INCR with EXPIRE. Simple and good enough for early stage.
func FixedWindowMiddleware(rdb *redis.Client, perMinute int) func(http.Handler) http.Handler {
	if perMinute <= 0 {
		perMinute = 60
	}
	window := time.Minute
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			keyID := gateway.APIKeyIDFrom(r.Context())
			if keyID.String() == "" {
				next.ServeHTTP(w, r)
				return
			}
			bucket := time.Now().Truncate(window).Unix()
			redisKey := fmt.Sprintf("rl:%s:%d", keyID, bucket)
			ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
			defer cancel()

			count, err := rdb.Incr(ctx, redisKey).Result()
			if err != nil {
				// fail-open if redis is down (don't block traffic).
				next.ServeHTTP(w, r)
				return
			}
			if count == 1 {
				_ = rdb.Expire(ctx, redisKey, window+5*time.Second).Err()
			}
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(perMinute))
			remaining := perMinute - int(count)
			if remaining < 0 {
				remaining = 0
			}
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			if int(count) > perMinute {
				httpx.WriteError(w, httpx.ErrTooManyRequests(""))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
