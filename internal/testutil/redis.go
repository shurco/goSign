package testutil

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/shurco/gosign/pkg/storage/redis"
)

const (
	testRedisAddr = "127.0.0.1:6390"
	testRedisPass = "stand"
)

// NewTestRedis makes the test Redis the global connection for one test. Tests share its data,
// so the keys must be unique. Without the server the test is skipped, but in CI it fails.
func NewTestRedis(t *testing.T) {
	t.Helper()

	prev := redis.Conn
	conn := redis.New(context.Background(), testRedisAddr, testRedisPass)
	t.Cleanup(func() {
		redis.Conn = prev
		_ = conn.Close()
	})

	if err := conn.Ping(); err != nil {
		if os.Getenv("CI") == "true" {
			t.Fatalf("test redis at %s: %v", testRedisAddr, err)
		}
		t.Skipf("skip: test redis unavailable at %s: %v", testRedisAddr, err)
	}
}

// StubRedis keeps values in memory and ignores their lifetime.
type StubRedis struct {
	redis.Handler // the methods below cover what the code under test calls

	mu     sync.Mutex
	values map[string]string
	getErr error
	setErr error
}

// UseRedis installs an empty StubRedis as the global connection for one test.
func UseRedis(t *testing.T) *StubRedis {
	t.Helper()

	stub := &StubRedis{values: map[string]string{}}
	prev := redis.Conn
	redis.Conn = stub
	t.Cleanup(func() { redis.Conn = prev })
	return stub
}

// FailGet makes every following Get return err; nil turns this off.
func (s *StubRedis) FailGet(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getErr = err
}

// FailSet makes every following Set return err; nil turns this off.
func (s *StubRedis) FailSet(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setErr = err
}

func (s *StubRedis) Set(key string, value any, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setErr != nil {
		return s.setErr
	}
	s.values[key] = fmt.Sprint(value)
	return nil
}

func (s *StubRedis) Get(key string) *goredis.StringCmd {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getErr != nil {
		return goredis.NewStringResult("", s.getErr)
	}
	value, ok := s.values[key]
	if !ok {
		return goredis.NewStringResult("", goredis.Nil)
	}
	return goredis.NewStringResult(value, nil)
}

func (s *StubRedis) Delete(key string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.values[key]; !ok {
		return 0, nil
	}
	delete(s.values, key)
	return 1, nil
}
