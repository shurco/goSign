package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

const (
	signUpEmail = "new@example.com"
	signUpBody  = `{"email":"new@example.com","password":"SecureP@ss1","first_name":"New","last_name":"User"}`
	signInBody  = `{"email":"new@example.com","password":"SecureP@ss1"}`
)

type sentMail struct{ email, token string }

type stubAuthMailer struct {
	ready         bool
	err           error
	verifications chan sentMail
	resets        chan sentMail
}

func (m *stubAuthMailer) Ready() bool { return m.ready }

func (m *stubAuthMailer) SendVerification(email, token string) error {
	if m.err == nil {
		m.verifications <- sentMail{email, token}
	}
	return m.err
}

func (m *stubAuthMailer) SendPasswordReset(email, token string) error {
	m.resets <- sentMail{email, token}
	return m.err
}

// useAuthMailer installs a ready stub. Its resets channel has no buffer:
// a password reset email blocks until the test receives it.
func useAuthMailer(t *testing.T) *stubAuthMailer {
	t.Helper()

	stub := &stubAuthMailer{ready: true, verifications: make(chan sentMail, 10), resets: make(chan sentMail)}
	prev := authMailer
	SetAuthMailer(stub)
	t.Cleanup(func() { SetAuthMailer(prev) })
	return stub
}

func assertResponse(t *testing.T, status int, body string, wantStatus int, wantMessage string) {
	t.Helper()

	if status != wantStatus || !strings.Contains(body, `"message":"`+wantMessage+`"`) {
		t.Errorf("got %d %s, want %d with message %q", status, body, wantStatus, wantMessage)
	}
}

func assertVerificationsSent(t *testing.T, m *stubAuthMailer, want int) {
	t.Helper()

	if got := len(m.verifications); got != want {
		t.Fatalf("verification emails = %d, want %d", got, want)
	}
}

func receiveReset(t *testing.T, m *stubAuthMailer) sentMail {
	t.Helper()

	select {
	case mail := <-m.resets:
		return mail
	case <-time.After(5 * time.Second):
		t.Fatal("no password reset email")
		return sentMail{}
	}
}

func verifyEmailStatus(t *testing.T, token string) int {
	t.Helper()

	app := setupTestApp()
	app.Get("/", VerifyEmail)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?token="+token, nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp.StatusCode
}

func ageTokens(t *testing.T, pool *pgxpool.Pool, table string) {
	t.Helper()

	if _, err := pool.Exec(t.Context(), `UPDATE `+table+` SET created_at = created_at - interval '61 seconds'`); err != nil {
		t.Fatalf("age tokens: %v", err)
	}
}

func TestSignUp_FirstUserNeedsNoEmail(t *testing.T) {
	pool := useTestDB(t)
	if _, err := pool.Exec(t.Context(), `TRUNCATE "user" CASCADE`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}
	mailer := useAuthMailer(t)
	mailer.ready = false

	status, body := postJSON(t, SignUp, signUpBody)

	assertResponse(t, status, body, http.StatusOK, "Registration successful. You can sign in now.")
	assertVerificationsSent(t, mailer, 0)
}

func TestSignUp_EmailTaken(t *testing.T) {
	useTestDB(t)
	useAuthMailer(t)

	status, body := postJSON(t, SignUp, strings.Replace(signUpBody, signUpEmail, testutil.User1.Email, 1))

	assertResponse(t, status, body, http.StatusBadRequest, "User with this email already exists")
	if !strings.Contains(body, `"code":"email_taken"`) {
		t.Errorf("body = %s, want the code email_taken", body)
	}
}

func TestSignUp_SendsVerificationLink(t *testing.T) {
	useTestDB(t)
	mailer := useAuthMailer(t)

	status, body := postJSON(t, SignUp, signUpBody)

	assertResponse(t, status, body, http.StatusOK, "Registration successful. Please check your email to verify your account.")
	assertVerificationsSent(t, mailer, 1)
	mail := <-mailer.verifications
	if mail.email != signUpEmail {
		t.Errorf("recipient = %q, want %q", mail.email, signUpEmail)
	}

	if got := verifyEmailStatus(t, mail.token); got != http.StatusOK {
		t.Errorf("first use of the link: status = %d, want 200", got)
	}
	user, err := queries.DB.GetUserByEmail(t.Context(), signUpEmail)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if !user.EmailVerified {
		t.Error("email is not verified")
	}
	if got := verifyEmailStatus(t, mail.token); got != http.StatusBadRequest {
		t.Errorf("second use of the link: status = %d, want 400", got)
	}
}

func TestSignUp_EmailNotConfigured(t *testing.T) {
	useTestDB(t)
	useAuthMailer(t).ready = false

	status, body := postJSON(t, SignUp, signUpBody)

	assertResponse(t, status, body, http.StatusServiceUnavailable, "Email is not configured. Contact the administrator.")
	if _, err := queries.DB.GetUserByEmail(t.Context(), signUpEmail); err == nil {
		t.Error("user was created")
	}
}

func TestSignUp_SMTPRefused(t *testing.T) {
	useTestDB(t)
	mailer := useAuthMailer(t)
	mailer.err = errors.New("smtp refused")

	status, body := postJSON(t, SignUp, signUpBody)
	assertResponse(t, status, body, http.StatusOK, "Account created, but the email could not be sent. Sign in to get a new link.")

	// SMTP is still down: the answer must not promise a link.
	status, body = postJSON(t, SignIn, signInBody)
	assertResponse(t, status, body, http.StatusBadRequest, "Please verify your email before logging in. The email could not be sent. Try again later.")

	// The undelivered links must not hold back the first one that can be sent.
	mailer.err = nil
	status, body = postJSON(t, SignIn, signInBody)
	assertResponse(t, status, body, http.StatusBadRequest, "Please verify your email before logging in. We sent you a new link.")
	assertVerificationsSent(t, mailer, 1)
	if got := verifyEmailStatus(t, (<-mailer.verifications).token); got != http.StatusOK {
		t.Errorf("verify status = %d, want 200", got)
	}
}

func TestSignIn_ResendsLinkOncePerMinute(t *testing.T) {
	pool := useTestDB(t)
	mailer := useAuthMailer(t)
	postJSON(t, SignUp, signUpBody)
	assertVerificationsSent(t, mailer, 1)

	signIn := func() {
		t.Helper()
		status, body := postJSON(t, SignIn, signInBody)
		assertResponse(t, status, body, http.StatusBadRequest, "Please verify your email before logging in. We sent you a new link.")
	}

	signIn()
	assertVerificationsSent(t, mailer, 1)

	ageTokens(t, pool, "email_verification_token")
	signIn()
	assertVerificationsSent(t, mailer, 2)
	signIn()
	assertVerificationsSent(t, mailer, 2)

	ageTokens(t, pool, "email_verification_token")
	status, body := postJSON(t, SignIn, `{"email":"`+signUpEmail+`","password":"WrongP@ss1"}`)
	assertResponse(t, status, body, http.StatusBadRequest, "Invalid email or password")
	assertVerificationsSent(t, mailer, 2)
}

func TestResendVerification_Concurrent(t *testing.T) {
	useTestDB(t)
	mailer := useAuthMailer(t)
	user, err := queries.DB.GetUserByEmail(t.Context(), testutil.User1.Email)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			<-start
			if err := resendVerification(t.Context(), user); err != nil {
				t.Errorf("resend: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()

	assertVerificationsSent(t, mailer, 1)
}

func TestForgotPassword_EmailNotConfigured(t *testing.T) {
	useTestDB(t)
	useAuthMailer(t).ready = false

	for _, email := range []string{testutil.User1.Email, "nobody@example.com"} {
		status, body := postJSON(t, ForgotPassword, `{"email":"`+email+`"}`)
		assertResponse(t, status, body, http.StatusServiceUnavailable, "Email is not configured. Contact the administrator.")
	}
}

func TestForgotPassword_SendsLinkInBackground(t *testing.T) {
	pool := useTestDB(t)
	testutil.UseRedis(t)
	mailer := useAuthMailer(t)

	// The stub blocks until receiveReset, so these answers do not wait for the email.
	for _, email := range []string{"nobody@example.com", testutil.User1.Email} {
		status, body := postJSON(t, ForgotPassword, `{"email":"`+email+`"}`)
		assertResponse(t, status, body, http.StatusOK, "If the email exists, a password reset link has been sent")
	}

	mail := receiveReset(t, mailer)
	if mail.email != testutil.User1.Email {
		t.Errorf("recipient = %q, want %q", mail.email, testutil.User1.Email)
	}
	var tokens int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM password_reset_token`).Scan(&tokens); err != nil {
		t.Fatalf("count tokens: %v", err)
	}
	if tokens != 1 {
		t.Errorf("reset tokens = %d, want 1", tokens)
	}

	status, body := postJSON(t, ResetPassword, `{"token":"`+mail.token+`","new_password":"BrandNewP@ss1"}`)
	assertResponse(t, status, body, http.StatusOK, "Password reset successfully")
}

func assertResetsSent(t *testing.T, m *stubAuthMailer, want int) {
	t.Helper()

	if got := len(m.resets); got != want {
		t.Fatalf("password reset emails = %d, want %d", got, want)
	}
}

func TestSendPasswordReset_OncePerMinute(t *testing.T) {
	pool := useTestDB(t)
	mailer := useAuthMailer(t)
	mailer.resets = make(chan sentMail, 10)

	// A refused email must not block the next request.
	mailer.err = errors.New("smtp refused")
	sendPasswordReset(testutil.User1.Email)
	assertResetsSent(t, mailer, 1)
	mailer.err = nil
	sendPasswordReset(testutil.User1.Email)
	assertResetsSent(t, mailer, 2)

	sendPasswordReset(testutil.User1.Email)
	assertResetsSent(t, mailer, 2)
	sendPasswordReset(testutil.User2.Email)
	assertResetsSent(t, mailer, 3)

	ageTokens(t, pool, "password_reset_token")
	sendPasswordReset(testutil.User1.Email)
	assertResetsSent(t, mailer, 4)
}

func TestSendPasswordReset_Concurrent(t *testing.T) {
	useTestDB(t)
	mailer := useAuthMailer(t)
	mailer.resets = make(chan sentMail, 10)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			<-start
			sendPasswordReset(testutil.User1.Email)
		})
	}
	close(start)
	wg.Wait()

	assertResetsSent(t, mailer, 1)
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
