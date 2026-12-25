package redis

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

var Conn Handler

// Config is ...
type Config struct {
	Address  string `toml:"address"`
	Password string `toml:"password"`
}

// Handler is ...
type Handler interface {
	Close() error
	Ping() error
	Set(key string, value any, expiration time.Duration) error
	Get(key string) *redis.StringCmd
	Delete(ctx context.Context, key string) (int64, error)
	// Increment counts one more under the key. The first call starts the window, and the key goes
	// away with its end. It returns the new count and the time left in the window.
	Increment(ctx context.Context, key string, window time.Duration) (count int64, left time.Duration, err error)
	// Decrement counts one less, if the key is still there.
	Decrement(ctx context.Context, key string) error

	Client() *redis.Client
}

// rdb is a Redis-backed implementation of the Handler interface.
type rdb struct {
	ctx    context.Context
	client *redis.Client
}

// New creates a new Handler backed by Redis using the given options.
func New(ctx context.Context, addr, password string) Handler {
	Conn = &rdb{
		ctx: ctx,
		client: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
			Protocol: 2, // Use RESP2 protocol for compatibility with older Redis versions

			ContextTimeoutEnabled: true, // else a deadline of the caller does not end the wait for an answer
		}),
	}
	return Conn
}

// Close closes the underlying Redis client's connections.
func (r *rdb) Close() error {
	return r.client.Close()
}

// Ping provides a way to ping a Redis server.
func (r *rdb) Ping() error {
	_, err := r.client.Ping(r.ctx).Result()
	return err
}

// Set is provides a way to set values in Redis.
func (r *rdb) Set(key string, value any, expiration time.Duration) error {
	return r.client.Set(r.ctx, key, value, expiration).Err()
}

// Get is provides a way to retrieve values from Redis.
func (r *rdb) Get(key string) *redis.StringCmd {
	return r.client.Get(r.ctx, key)
}

// Delete is provides a way to delete values from Redis.
func (r *rdb) Delete(ctx context.Context, key string) (int64, error) {
	return r.client.Del(ctx, key).Result()
}

// One script, so that no other command runs in between and no key stays without an expiry.
var increment = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
local left = redis.call('PTTL', KEYS[1])
if left < 0 then
	left = tonumber(ARGV[1])
	redis.call('PEXPIRE', KEYS[1], left)
end
return {count, left}`)

func (r *rdb) Increment(ctx context.Context, key string, window time.Duration) (count int64, left time.Duration, err error) {
	result, err := increment.Run(ctx, r.client, []string{key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return 0, 0, err
	}
	return result[0], time.Duration(result[1]) * time.Millisecond, nil
}

// DECR alone would create a key without an expiry when the window has just ended.
var decrement = redis.NewScript(`
if tonumber(redis.call('GET', KEYS[1]) or '0') > 0 then
	redis.call('DECR', KEYS[1])
end
return 1`)

func (r *rdb) Decrement(ctx context.Context, key string) error {
	return decrement.Run(ctx, r.client, []string{key}).Err()
}

// Client is provides a way to obtain a Redis client.
func (r *rdb) Client() *redis.Client {
	return r.client
}
