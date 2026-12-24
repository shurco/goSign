package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/storage/redis"
)

const newPassword = "BrandNewP@ss1"

// signInAs signs a fixture user in and returns the refresh token.
func signInAs(t *testing.T, email, password string) string {
	t.Helper()

	status, body := postJSON(t, SignIn, `{"email":"`+email+`","password":"`+password+`"}`)
	if status != http.StatusOK {
		t.Fatalf("sign-in: %d %s", status, body)
	}
	return refreshTokenFrom(t, body)
}

func refreshTokenFrom(t *testing.T, body string) string {
	t.Helper()

	var answer struct {
		Data struct {
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if answer.Data.RefreshToken == "" {
		t.Fatalf("no refresh token in %s", body)
	}
	return answer.Data.RefreshToken
}

func refreshWith(t *testing.T, token string) (int, string) {
	t.Helper()
	return postJSON(t, RefreshToken, `{"refresh_token":"`+token+`"}`)
}

func newResetToken(t *testing.T, userID string) string {
	t.Helper()

	token, err := queries.DB.CreatePasswordResetToken(t.Context(), userID, time.Hour)
	if err != nil {
		t.Fatalf("create reset token: %v", err)
	}
	return token
}

func resetWith(t *testing.T, token, password string) (int, string) {
	t.Helper()
	return postJSON(t, ResetPassword, `{"token":"`+token+`","new_password":"`+password+`"}`)
}

func TestResetPassword_EndsOldSessions(t *testing.T) {
	useTestDB(t)
	testutil.UseRedis(t)
	first := signInAs(t, testutil.User1.Email, "user123")
	second := signInAs(t, testutil.User1.Email, "user123")
	foreign := signInAs(t, testutil.User2.Email, "user234")

	// A refreshed session is an old session too.
	status, body := refreshWith(t, first)
	if status != http.StatusOK {
		t.Fatalf("refresh before the reset: %d %s", status, body)
	}
	first = refreshTokenFrom(t, body)

	status, body = resetWith(t, newResetToken(t, testutil.User1.ID), newPassword)
	assertResponse(t, status, body, http.StatusOK, "Password reset successfully")

	for _, token := range []string{first, second} {
		if status, body := refreshWith(t, token); status != http.StatusUnauthorized {
			t.Errorf("old session: %d %s, want 401", status, body)
		}
	}
	if status, body := refreshWith(t, foreign); status != http.StatusOK {
		t.Errorf("session of another user: %d %s, want 200", status, body)
	}

	// A sign-in within the same second must not count as an old session.
	if status, body := refreshWith(t, signInAs(t, testutil.User1.Email, newPassword)); status != http.StatusOK {
		t.Errorf("new session: %d %s, want 200", status, body)
	}
}

func TestResetPassword_SessionsNotEnded(t *testing.T) {
	useTestDB(t)
	stub := testutil.UseRedis(t)
	session := signInAs(t, testutil.User1.Email, "user123")
	link := newResetToken(t, testutil.User1.ID)

	stub.FailSet(errors.New("redis is down"))
	status, body := resetWith(t, link, newPassword)
	assertResponse(t, status, body, http.StatusInternalServerError, "The password was changed, but the old sessions are still active. Please try again.")

	// The same link must work again, or nobody could end the old sessions.
	stub.FailSet(nil)
	status, body = resetWith(t, link, newPassword)
	assertResponse(t, status, body, http.StatusOK, "Password reset successfully")
	if status, body := refreshWith(t, session); status != http.StatusUnauthorized {
		t.Errorf("old session: %d %s, want 401", status, body)
	}
}

// The old password is right when it is compared, but the reset ends before the tokens are created.
func TestSignIn_PasswordResetMeanwhile(t *testing.T) {
	useTestDB(t)
	testutil.UseRedis(t)
	prev := comparePasswords
	comparePasswords = func(hash, pwd string) bool {
		ok := prev(hash, pwd)
		if err := services.EndUserSessions(testutil.User1.ID); err != nil {
			t.Errorf("end sessions: %v", err)
		}
		return ok
	}
	t.Cleanup(func() { comparePasswords = prev })

	status, body := postJSON(t, SignIn, `{"email":"`+testutil.User1.Email+`","password":"user123"}`)

	assertResponse(t, status, body, http.StatusBadRequest, "Invalid email or password")
}

// bcrypt takes 72 bytes, and a Cyrillic letter has two.
func TestPasswordLongerThanBcryptTakes(t *testing.T) {
	useTestDB(t)
	useAuthMailer(t)
	testutil.UseRedis(t)
	link := newResetToken(t, testutil.User1.ID)
	signUp := func(password string) (int, string) {
		return postJSON(t, SignUp, `{"email":"`+signUpEmail+`","password":"`+password+`","first_name":"New","last_name":"User"}`)
	}

	const limit = " is too long: at most 72 Latin or 36 Cyrillic characters (72 bytes)"
	for _, tooLong := range []string{strings.Repeat("ж", 40), strings.Repeat("ж", 36) + "a", strings.Repeat("a", 73)} {
		status, body := signUp(tooLong)
		assertResponse(t, status, body, http.StatusBadRequest, "Password"+limit)
		status, body = resetWith(t, link, tooLong)
		assertResponse(t, status, body, http.StatusBadRequest, "NewPassword"+limit)
	}

	longest := strings.Repeat("ж", 36)
	status, body := signUp(longest)
	assertResponse(t, status, body, http.StatusOK, "Registration successful. Please check your email to verify your account.")
	status, body = resetWith(t, link, longest)
	assertResponse(t, status, body, http.StatusOK, "Password reset successfully")
	signInAs(t, testutil.User1.Email, longest)
}

// redisWithoutDelete answers every Delete with an error.
type redisWithoutDelete struct{ redis.Handler }

func (redisWithoutDelete) Delete(string) (int64, error) { return 0, errors.New("redis is down") }

func TestRefreshToken_RedisErrorKeepsSession(t *testing.T) {
	useTestDB(t)
	stub := testutil.UseRedis(t)
	session := signInAs(t, testutil.User1.Email, "user123")

	stub.FailGet(errors.New("redis is down"))
	if status, body := refreshWith(t, session); status != http.StatusInternalServerError {
		t.Errorf("old token not read: %d %s, want 500", status, body)
	}
	stub.FailGet(nil)

	stub.FailSet(errors.New("redis is down"))
	if status, body := refreshWith(t, session); status != http.StatusInternalServerError {
		t.Errorf("new token not stored: %d %s, want 500", status, body)
	}
	stub.FailSet(nil)

	redis.Conn = redisWithoutDelete{stub}
	if status, body := refreshWith(t, session); status != http.StatusInternalServerError {
		t.Errorf("old token not deleted: %d %s, want 500", status, body)
	}
	redis.Conn = stub

	if status, body := refreshWith(t, session); status != http.StatusOK {
		t.Errorf("Redis works again: %d %s, want 200", status, body)
	}
}

func TestRefreshToken_SingleUse(t *testing.T) {
	useTestDB(t)
	testutil.UseRedis(t)
	session := signInAs(t, testutil.User1.Email, "user123")

	start := make(chan struct{})
	var refreshed atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			<-start
			if status, _ := refreshWith(t, session); status == http.StatusOK {
				refreshed.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()

	if got := refreshed.Load(); got != 1 {
		t.Errorf("%d refreshes with one token succeeded, want 1", got)
	}
}
