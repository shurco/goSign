package middleware

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/secrets"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// redisTimeout is what a limit may add to a request while Redis does not answer.
const redisTimeout = time.Second

// Limit lets Max requests with the same key through in a Window, which starts with the first of
// them. The counters are in Redis, so all processes of the server share them.
//
// While Redis is down every request passes, or nobody could work. Nobody signs in at that time
// either: the refresh token is stored in Redis.
type Limit struct {
	Name   string
	Max    int
	Window time.Duration
}

// RateLimit is a Limit for a route. A request with an empty key is not counted.
func RateLimit(name string, limit int, window time.Duration, key func(fiber.Ctx) string) fiber.Handler {
	l := Limit{Name: name, Max: limit, Window: window}
	return func(c fiber.Ctx) error {
		if k := key(c); k != "" {
			if err := l.Take(c, k); err != nil {
				return err
			}
		}
		return c.Next()
	}
}

// Take counts a request. The error is the answer 429.
func (l Limit) Take(c fiber.Ctx, key string) error {
	if wait := l.Count(c.Context(), key); wait > 0 {
		return TooManyRequests(c, wait)
	}
	return nil
}

// Count counts a request and returns how long the sender must wait, zero if it may pass.
func (l Limit) Count(ctx context.Context, key string) time.Duration {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()

	count, left, err := redis.Conn.Increment(ctx, l.key(key), l.Window)
	if err != nil {
		warnRedisDown(err)
		return 0
	}
	if count <= int64(l.Max) {
		return 0
	}
	return max(left, time.Second)
}

// GiveBack takes one counted request off again.
func (l Limit) GiveBack(ctx context.Context, key string) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()

	if err := redis.Conn.Decrement(ctx, l.key(key)); err != nil {
		warnRedisDown(err)
	}
}

// Reset forgets all counted requests.
func (l Limit) Reset(ctx context.Context, key string) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()

	if _, err := redis.Conn.Delete(ctx, l.key(key)); err != nil {
		warnRedisDown(err)
	}
}

func (l Limit) key(key string) string { return "rate:" + l.Name + ":" + key }

// TooManyRequests is the answer 429 to a sender who must wait.
func TooManyRequests(c fiber.Ctx, wait time.Duration) error {
	seconds := int(math.Ceil(wait.Seconds()))
	c.Set(fiber.HeaderRetryAfter, strconv.Itoa(seconds))
	return webutil.NewError(fiber.StatusTooManyRequests, webutil.CodeRateLimited, fmt.Sprintf("Too many requests. Try again in %d seconds", seconds))
}

var redisDownWarnedAt atomic.Int64 // Unix time

// warnRedisDown warns once a minute at most: every request comes here while Redis is down.
func warnRedisDown(err error) {
	now, last := time.Now().Unix(), redisDownWarnedAt.Load()
	if now-last >= 60 && redisDownWarnedAt.CompareAndSwap(last, now) {
		logging.Log.Error().Err(err).Msg("Redis does not answer: the limits of requests do not work")
	}
}

// ClientNetwork is the address of the client as a key of a Limit. An IPv6 client has a whole /64
// to take addresses from, so it counts as one.
func ClientNetwork(c fiber.Ctx) string {
	addr, err := netip.ParseAddr(c.IP())
	if err != nil {
		return strings.Clone(c.IP())
	}
	addr = addr.Unmap()
	bits := addr.BitLen()
	if addr.Is6() {
		bits = 64
	}
	return netip.PrefixFrom(addr, bits).Masked().String()
}

// PrincipalKey is the user of the request, or the organization of its API key.
func PrincipalKey(c fiber.Ctx) string {
	p := authz.From(c)
	if p.Kind == authz.KindAPIKey {
		return "apikey:" + p.OrgID
	}
	return "user:" + p.UserID
}

// WriterKey is PrincipalKey for a request that changes something, and empty for one that reads.
func WriterKey(c fiber.Ctx) string {
	if c.Method() == fiber.MethodGet || c.Method() == fiber.MethodHead {
		return ""
	}
	return PrincipalKey(c)
}

// RefreshKey is the user of the refresh token in the body, or the client if the token is not from
// this server. The web app refreshes every 15 minutes in every open browser, and a whole office can
// have one address.
func RefreshKey(c fiber.Ctx) string {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if c.Bind().JSON(&body) == nil {
		if claims, err := ParseToken(body.RefreshToken, TokenRefresh); err == nil {
			return "user:" + claims.Subject
		}
	}
	return ClientNetwork(c)
}

// EmailKey stands for an email address, so that Redis does not store it. The case does not
// matter, as in the search for a user.
func EmailKey(email string) string {
	return base64.RawURLEncoding.EncodeToString(secrets.MAC("rate limit", []byte(strings.ToLower(email))))
}
