package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	goredis "github.com/redis/go-redis/v9"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/internal/session"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/storage/redis"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	// challengeTTL is the time between the password and the code.
	challengeTTL = 5 * time.Minute
	// challengeTries is how many wrong codes end a challenge.
	challengeTries = 5
)

// challenge is a sign-in that has passed the password or the provider and waits for its code.
type challenge struct {
	UserID string `json:"user_id"`
	// Proof stands for the password hash at the first step: a change of the password ends the
	// challenge.
	Proof  string         `json:"proof"`
	Method session.Method `json:"method"`
}

// passwordProof stands for the password hash of a user while a sign-in waits in Redis. It is a MAC with
// the key of the server: whoever reads Redis learns nothing about the password.
func passwordProof(passwordHash string) string {
	return hex.EncodeToString(secrets.MAC("password proof", []byte(passwordHash)))
}

// sha256Hex is for random tokens only, never for a password or its hash.
func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// challengeKey is the Redis key of a challenge. Whoever reads Redis does not learn the token.
func challengeKey(token string) string {
	return "2fa_challenge:" + sha256Hex(token)
}

// startChallenge keeps that the user has passed the first step and returns the token that the code
// comes with.
func startChallenge(user *queries.UserRecord, method session.Method) (string, error) {
	value, err := json.Marshal(challenge{UserID: user.ID, Proof: passwordProof(user.Password), Method: method})
	if err != nil {
		return "", err
	}
	token := rand.Text()
	if err := redis.Conn.Set(challengeKey(token), string(value), challengeTTL); err != nil {
		return "", fmt.Errorf("failed to store the 2FA challenge: %w", err)
	}
	return token, nil
}

// TwoFactorChallenge is the second step of a sign-in: a code of the app or a recovery code opens the
// session. A challenge works once, and five wrong codes end it. Wrong codes also count against the
// address as wrong passwords do, so new challenges do not give more guesses.
func TwoFactorChallenge(c fiber.Ctx) error {
	request := &models.TwoFactorChallenge{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	ctx := c.Context()

	key := challengeKey(request.Challenge)
	user, method, err := challengedUser(c, key)
	if err != nil {
		return err
	}
	// Counted before the code is looked at: counting afterwards would let many guesses through at once.
	tries, _, err := redis.Conn.Increment(ctx, key+":tries", challengeTTL)
	if err != nil {
		return fmt.Errorf("failed to count the try: %w", err)
	}
	if tries > challengeTries {
		return errSignInExpired
	}
	if err := takeAttempt(c, user.Email); err != nil {
		return err
	}

	err = useCode(ctx, user.ID, request.Code)
	if errors.Is(err, errInvalid2FACode) {
		ended := tries >= challengeTries
		// Who guesses can leave a challenge before its end and take a new one: the codes of a day
		// are counted too.
		if wrongCodesPerUser.Count(ctx, user.ID) > 0 || ended {
			tellWrongCodes(ctx, user.ID)
		}
		if !ended {
			return err
		}
		if _, err := redis.Conn.Delete(ctx, key); err != nil {
			return fmt.Errorf("failed to end the 2FA challenge: %w", err)
		}
		return errSignInExpired
	}
	giveAttemptBack(c, user.Email)
	if err != nil {
		return err
	}

	claimed, err := redis.Conn.Delete(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to end the 2FA challenge: %w", err)
	}
	if claimed == 0 {
		return errSignInExpired
	}
	return openSession(c, user, method)
}

// tellWrongCodes sends the email about wrong codes; the queue lets one a day through. A failure is
// only logged: the code stays wrong.
func tellWrongCodes(ctx context.Context, userID string) {
	payload := jobs.WrongCodes{SecurityNotice: jobs.SecurityNotice{UserID: userID, Template: "two_factor_wrong_codes"}}
	if err := jobs.Enqueue(ctx, queries.DB.Pool, jobs.KindSecurityNotice, payload, time.Time{}); err != nil {
		logging.Log.Err(err).Str("user_id", userID).Msg("Failed to tell about wrong codes")
	}
}

// challengedUser returns the user of a challenge that still holds: the password and 2FA are as they
// were at the first step.
func challengedUser(c fiber.Ctx, key string) (*queries.UserRecord, session.Method, error) {
	value, err := redis.Conn.Get(key).Result()
	if errors.Is(err, goredis.Nil) {
		return nil, "", errSignInExpired
	}
	if err != nil {
		return nil, "", fmt.Errorf("failed to read the 2FA challenge: %w", err)
	}
	var pending challenge
	if err := json.Unmarshal([]byte(value), &pending); err != nil {
		return nil, "", fmt.Errorf("failed to read the 2FA challenge: %w", err)
	}
	user, err := queries.DB.GetUserByID(c.Context(), pending.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", errSignInExpired
	}
	if err != nil {
		return nil, "", err
	}
	if !user.OTPEnabled || passwordProof(user.Password) != pending.Proof {
		return nil, "", errSignInExpired
	}
	return user, pending.Method, nil
}
