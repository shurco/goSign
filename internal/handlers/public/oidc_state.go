package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	goredis "github.com/redis/go-redis/v9"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/oidc"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/storage/redis"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	// oidcStateTTL is the time to sign in at the provider.
	oidcStateTTL = 10 * time.Minute
	// oidcCodeTTL is the time the web app has to take the sign-in.
	oidcCodeTTL = time.Minute
	// oidcConfirmTTL is the time to type the code of 2FA after a confirmation.
	oidcConfirmTTL = 10 * time.Minute

	// oidcCookie binds a way through the provider to the browser that has started it. It is Lax: the
	// way back comes from the site of the provider.
	oidcCookie = "firmisto_oidc"
)

var errConfirmExpired = webutil.NewError(fiber.StatusBadRequest, webutil.CodeOIDCConfirmExpired, "Confirm again through the sign-in provider")

// oidcState is what waits for the provider to send the browser back.
type oidcState struct {
	Flow    oidc.Flow `json:"flow"`
	Browser string    `json:"browser"` // the hash of the cookie
}

// oidcProof is a person whom the provider has just named, under a code that works once.
type oidcProof struct {
	UserID string `json:"user_id"`
	// Proof stands for the password hash at that moment: a change of the password ends the code.
	Proof   string `json:"proof"`
	Browser string `json:"browser"`
	Confirm bool   `json:"confirm"` // of a signed in person, not a sign-in
}

// Redis keeps only hashes of the state and the code: whoever reads it does not learn them.
func oidcStateKey(state string) string { return "oidc_state:" + sha256Hex(state) }

func oidcCodeKey(code string) string { return "oidc_code:" + sha256Hex(code) }

func putRecord(key string, record any, ttl time.Duration) error {
	value, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := redis.Conn.Set(key, string(value), ttl); err != nil {
		return fmt.Errorf("failed to store the sign-in: %w", err)
	}
	return nil
}

func readRecord(key string, record any) (found bool, err error) {
	value, err := redis.Conn.Get(key).Result()
	if errors.Is(err, goredis.Nil) {
		return false, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(value), record)
	}
	if err != nil {
		return false, fmt.Errorf("failed to read the sign-in: %w", err)
	}
	return true, nil
}

// claimRecord uses the record up: of requests at the same moment only one gets true.
func claimRecord(ctx context.Context, key string) (bool, error) {
	deleted, err := redis.Conn.Delete(ctx, key)
	if err != nil {
		return false, fmt.Errorf("failed to end the sign-in: %w", err)
	}
	return deleted == 1, nil
}

// setBrowserCookie sets the cookie that binds a way to the browser; an empty value takes it away.
func setBrowserCookie(c fiber.Ctx, value string) {
	maxAge := int((oidcStateTTL + oidcCodeTTL).Seconds())
	if value == "" {
		maxAge = -1
	}
	c.Cookie(&fiber.Cookie{
		Name: oidcCookie, Value: value, Path: "/v1/auth", MaxAge: maxAge,
		HTTPOnly: true, Secure: strings.HasPrefix(config.Data().AppURL, "https://"), SameSite: fiber.CookieSameSiteLaxMode,
	})
}

func fromBrowser(c fiber.Ctx, hash string) bool {
	return subtle.ConstantTimeCompare([]byte(sha256Hex(c.Cookies(oidcCookie))), []byte(hash)) == 1
}

// oidcConfirmation checks that the user has just confirmed who they are through the provider, which
// stands in for a password that the account does not have. spend uses the confirmation up; call it
// right before the change.
func oidcConfirmation(ctx context.Context, user *queries.UserRecord, code string) (spend func() error, err error) {
	key := oidcCodeKey(code)
	var proof oidcProof
	found, err := readRecord(key, &proof)
	if err != nil {
		return nil, err
	}
	if !found || !proof.Confirm || proof.UserID != user.ID || proof.Proof != passwordProof(user.Password) {
		return nil, errConfirmExpired
	}
	return func() error {
		claimed, err := claimRecord(ctx, key)
		if err == nil && !claimed {
			err = errConfirmExpired
		}
		return err
	}, nil
}
