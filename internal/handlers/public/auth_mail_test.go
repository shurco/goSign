package handlers

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

const (
	signUpEmail = "new@example.com"
	signUpBody  = `{"email":"new@example.com","password":"SecureP@ss1","first_name":"New","last_name":"User"}`
	signInBody  = `{"email":"new@example.com","password":"SecureP@ss1"}`

	verifyLink    = "/auth/verify-email#token="
	resetLink     = "/auth/password/reset#token="
	forgotMessage = "If the email exists, a password reset link has been sent"
)

func assertResponse(t *testing.T, status int, body string, wantStatus int, wantMessage string) {
	t.Helper()

	if status != wantStatus || !strings.Contains(body, `"message":"`+wantMessage+`"`) {
		t.Errorf("got %d %s, want %d with message %q", status, body, wantStatus, wantMessage)
	}
}

func assertSent(t *testing.T, m *mailbox.Mailbox, want int) {
	t.Helper()

	if got := m.Run(t); len(got) != want {
		t.Fatalf("emails = %+v, want %d", got, want)
	}
}

func verifyEmailStatus(t *testing.T, token string) int {
	t.Helper()

	status, _ := postJSON(t, VerifyEmail, `{"token":"`+token+`"}`)
	return status
}

// ageJobs lets a minute pass for the limit of one email a minute.
func ageJobs(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	if _, err := pool.Exec(t.Context(), `UPDATE job SET created_at = created_at - interval '61 seconds'`); err != nil {
		t.Fatalf("age jobs: %v", err)
	}
}

// useOpenDB is useTestDB of a server where anybody can sign up.
func useOpenDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool := useTestDB(t)
	testutil.OpenRegistration(t, pool)
	return pool
}

func TestSetup_FirstUserNeedsNoEmail(t *testing.T) {
	pool := useTestDB(t)
	if _, err := pool.Exec(t.Context(), `TRUNCATE "user" CASCADE`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}

	if err := queries.CheckSecretKey(t.Context(), pool); err != nil { // the token is bound to what a start writes
		t.Fatalf("CheckSecretKey: %v", err)
	}
	token, err := SetupToken(t.Context())
	if err != nil {
		t.Fatalf("SetupToken: %v", err)
	}

	status, body := postJSON(t, Setup, `{"token":"`+token+`",`+strings.TrimPrefix(signUpBody, "{"))

	assertResponse(t, status, body, http.StatusOK, "Registration successful. You can sign in now.")
	assertSent(t, mailbox.Use(t, pool, nil), 0)
}

func TestSignUp_EmailTaken(t *testing.T) {
	mailbox.Use(t, useOpenDB(t), nil)

	status, body := postJSON(t, SignUp, strings.Replace(signUpBody, signUpEmail, testutil.User1.Email, 1))

	assertResponse(t, status, body, http.StatusBadRequest, "User with this email already exists")
	if !strings.Contains(body, `"code":"email_taken"`) {
		t.Errorf("body = %s, want the code email_taken", body)
	}
}

func TestSignUp_SendsVerificationLink(t *testing.T) {
	mail := mailbox.Use(t, useOpenDB(t), nil)

	status, body := postJSON(t, SignUp, signUpBody)

	assertResponse(t, status, body, http.StatusOK, "Registration successful. Please check your email to verify your account.")
	token := mail.One(t, signUpEmail).Link(t, verifyLink)

	if got := verifyEmailStatus(t, token); got != http.StatusOK {
		t.Errorf("first use of the link: status = %d, want 200", got)
	}
	user, err := queries.DB.GetUserByEmail(t.Context(), signUpEmail)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if !user.EmailVerified {
		t.Error("email is not verified")
	}
	if got := verifyEmailStatus(t, token); got != http.StatusBadRequest {
		t.Errorf("second use of the link: status = %d, want 400", got)
	}
}

func TestSignUp_EmailNotConfigured(t *testing.T) {
	useOpenDB(t)

	status, body := postJSON(t, SignUp, signUpBody)

	assertResponse(t, status, body, http.StatusServiceUnavailable, "Email is not configured. Contact the administrator.")
	if _, err := queries.DB.GetUserByEmail(t.Context(), signUpEmail); err == nil {
		t.Error("user was created")
	}
}

// Without a mail server the answer must not promise a link.
func TestSignIn_EmailNotConfigured(t *testing.T) {
	pool := useOpenDB(t)
	mail := mailbox.Use(t, pool, nil)
	postJSON(t, SignUp, signUpBody)
	assertSent(t, mail, 1)
	ageJobs(t, pool)
	if _, err := pool.Exec(t.Context(), `UPDATE setting SET value = value || '{"smtp_host":""}' WHERE key = 'smtp'`); err != nil {
		t.Fatalf("remove the mail server: %v", err)
	}

	status, body := postJSON(t, SignIn, signInBody)
	assertResponse(t, status, body, http.StatusServiceUnavailable, "Email is not configured. Contact the administrator.")
	mail.Up(t)
	assertSent(t, mail, 0)
}

func TestSignIn_ResendsLinkOncePerMinute(t *testing.T) {
	pool := useOpenDB(t)
	mail := mailbox.Use(t, pool, nil)
	postJSON(t, SignUp, signUpBody)
	assertSent(t, mail, 1)

	signIn := func() {
		t.Helper()
		status, body := postJSON(t, SignIn, signInBody)
		assertResponse(t, status, body, http.StatusBadRequest, "Please verify your email before logging in. We sent you a new link.")
	}

	signIn()
	assertSent(t, mail, 0)

	ageJobs(t, pool)
	signIn()
	assertSent(t, mail, 1)
	signIn()
	assertSent(t, mail, 0)

	ageJobs(t, pool)
	status, body := postJSON(t, SignIn, `{"email":"`+signUpEmail+`","password":"WrongP@ss1"}`)
	assertResponse(t, status, body, http.StatusBadRequest, "Invalid email or password")
	assertSent(t, mail, 0)
}

func TestForgotPassword_EmailNotConfigured(t *testing.T) {
	useTestDB(t)

	for _, email := range []string{testutil.User1.Email, "nobody@example.com"} {
		status, body := postJSON(t, ForgotPassword, `{"email":"`+email+`"}`)
		assertResponse(t, status, body, http.StatusServiceUnavailable, "Email is not configured. Contact the administrator.")
	}
}

func TestForgotPassword_SendsLink(t *testing.T) {
	mail := mailbox.Use(t, useTestDB(t), nil)
	testutil.UseRedis(t)

	for _, email := range []string{"nobody@example.com", testutil.User1.Email} {
		status, body := postJSON(t, ForgotPassword, `{"email":"`+email+`"}`)
		assertResponse(t, status, body, http.StatusOK, forgotMessage)
	}

	token := mail.One(t, testutil.User1.Email).Link(t, resetLink)
	status, body := postJSON(t, ResetPassword, `{"token":"`+token+`","new_password":"BrandNewP@ss1"}`)
	assertResponse(t, status, body, http.StatusOK, "Password reset successfully")
}

func TestForgotPassword_OncePerMinute(t *testing.T) {
	pool := useTestDB(t)
	mail := mailbox.Use(t, pool, nil)
	var wg sync.WaitGroup
	forgot := func(email string) {
		if status, body := postJSON(t, ForgotPassword, `{"email":"`+email+`"}`); status != http.StatusOK {
			t.Errorf("forgot: %d %s", status, body)
		}
	}

	for i := range 8 {
		wg.Go(func() { forgot([]string{testutil.User1.Email, "User1@Firmisto.local"}[i%2]) })
	}
	wg.Wait()
	assertSent(t, mail, 1)
	forgot(testutil.User1.Email)
	assertSent(t, mail, 0)
	forgot(testutil.User2.Email)
	assertSent(t, mail, 1)

	ageJobs(t, pool)
	forgot(testutil.User1.Email)
	assertSent(t, mail, 1)
}

func TestResetPassword_RetiresAllUserTokens(t *testing.T) {
	useTestDB(t)
	testutil.UseRedis(t)
	newToken := func(userID string) string {
		t.Helper()
		token, err := queries.DB.CreatePasswordResetToken(t.Context(), userID, time.Hour)
		if err != nil {
			t.Fatalf("create token: %v", err)
		}
		return token
	}
	reset := func(token string) (int, string) {
		t.Helper()
		return postJSON(t, ResetPassword, `{"token":"`+token+`","new_password":"BrandNewP@ss1"}`)
	}
	used, unused, foreign := newToken(testutil.User1.ID), newToken(testutil.User1.ID), newToken(testutil.User2.ID)

	status, body := reset(used)
	assertResponse(t, status, body, http.StatusOK, "Password reset successfully")

	for _, token := range []string{used, unused} {
		status, body = reset(token)
		assertResponse(t, status, body, http.StatusBadRequest, "Invalid or expired token")
	}
	status, body = reset(foreign)
	assertResponse(t, status, body, http.StatusOK, "Password reset successfully")
}
