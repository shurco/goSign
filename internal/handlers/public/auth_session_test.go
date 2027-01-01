package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const newPassword = "BrandNewP@ss1"

// sendWithCookie posts the body with the refresh token in the cookie, and returns the refresh token of
// the cookie in the answer, empty without one.
func sendWithCookie(t *testing.T, handler fiber.Handler, body, refresh string) (status int, answer, cookie string) {
	t.Helper()

	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Post("/", handler)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if refresh != "" {
		req.AddCookie(&http.Cookie{Name: middleware.RefreshCookie, Value: refresh})
	}
	resp, err := app.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	for _, c := range resp.Cookies() {
		if c.Name == middleware.RefreshCookie {
			cookie = c.Value
		}
	}
	return resp.StatusCode, string(raw), cookie
}

// signInAs signs a fixture user in and returns the refresh token.
func signInAs(t *testing.T, email, password string) string {
	t.Helper()

	status, body, refresh := sendWithCookie(t, SignIn, `{"email":"`+email+`","password":"`+password+`"}`, "")
	if status != http.StatusOK || refresh == "" {
		t.Fatalf("sign-in: %d %s, cookie %q", status, body, refresh)
	}
	return refresh
}

func refreshWith(t *testing.T, token string) (status int, body, next string) {
	t.Helper()
	return sendWithCookie(t, RefreshToken, "", token)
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
	status, body, first := refreshWith(t, first)
	if status != http.StatusOK || first == "" {
		t.Fatalf("refresh before the reset: %d %s", status, body)
	}

	status, body = resetWith(t, newResetToken(t, testutil.User1.ID), newPassword)
	assertResponse(t, status, body, http.StatusOK, "Password reset successfully")

	for _, token := range []string{first, second} {
		if status, body, _ := refreshWith(t, token); status != http.StatusUnauthorized {
			t.Errorf("old session: %d %s, want 401", status, body)
		}
	}
	if status, body, _ := refreshWith(t, foreign); status != http.StatusOK {
		t.Errorf("session of another user: %d %s, want 200", status, body)
	}

	// A sign-in within the same second must not count as an old session.
	if status, body, _ := refreshWith(t, signInAs(t, testutil.User1.Email, newPassword)); status != http.StatusOK {
		t.Errorf("new session: %d %s, want 200", status, body)
	}
}

// The old password is right when it is compared, but the reset ends before the tokens are created.
func TestSignIn_PasswordResetMeanwhile(t *testing.T) {
	pool := useTestDB(t)
	testutil.UseRedis(t)
	prev := comparePasswords
	comparePasswords = func(hash, pwd string) bool {
		ok := prev(hash, pwd)
		if _, err := pool.Exec(t.Context(), `UPDATE "user" SET password = 'changed', current_sign_in_ip = NULL WHERE id = $1`, testutil.User1.ID); err != nil {
			t.Errorf("end sessions: %v", err)
		}
		return ok
	}
	t.Cleanup(func() { comparePasswords = prev })

	status, body := postJSON(t, SignIn, `{"email":"`+testutil.User1.Email+`","password":"user123"}`)

	assertResponse(t, status, body, http.StatusBadRequest, "Invalid email or password")
	var known bool // else the limit of failed sign-ins would let this network in
	if err := pool.QueryRow(t.Context(), `SELECT current_sign_in_ip IS NOT NULL FROM "user" WHERE id = $1`, testutil.User1.ID).Scan(&known); err != nil || known {
		t.Errorf("the network of the failed sign-in is known: %t, %v", known, err)
	}
}

// bcrypt takes 72 bytes, and a Cyrillic letter has two.
func TestPasswordLongerThanBcryptTakes(t *testing.T) {
	mailbox.Use(t, useOpenDB(t), nil)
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
