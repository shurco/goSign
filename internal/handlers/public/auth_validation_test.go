package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
	"github.com/shurco/firmisto/pkg/security/password"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// useTestDB points the global query set at an isolated database for one test.
func useTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool := testutil.NewTestDB(t)
	prev := queries.DB
	queries.New(pool)
	t.Cleanup(func() { queries.DB = prev })
	return pool
}

func postJSON(t *testing.T, handler fiber.Handler, body string) (int, string) {
	t.Helper()

	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Post("/", handler)

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, string(respBody)
}

func TestSignUp_WeakPasswordRejected(t *testing.T) {
	useTestDB(t)
	const email = "weak@firmisto.local"

	status, body := postJSON(t, SignUp, `{"email":"`+email+`","password":"1","first_name":"Weak","last_name":"User"}`)

	if status != http.StatusBadRequest {
		t.Errorf("status = %d, want %d, body = %s", status, http.StatusBadRequest, body)
	}
	if _, err := queries.DB.GetUserByEmail(t.Context(), email); err == nil {
		t.Error("user with a weak password was created")
	}
}

// The fixture password is shorter than the current minimum for new passwords.
func TestSignIn_ShortLegacyPassword(t *testing.T) {
	pool := useTestDB(t)
	mailbox.Use(t, pool, nil) // without a mail server the answer is about that
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET email_verified = false WHERE id = $1`, testutil.User1.ID); err != nil {
		t.Fatalf("unverify user: %v", err)
	}

	status, body := postJSON(t, SignIn, `{"email":"`+testutil.User1.Email+`","password":"user123"}`)

	if status != http.StatusBadRequest || !strings.Contains(body, "verify your email") {
		t.Errorf("status = %d, body = %s, want 400 with %q", status, body, "verify your email")
	}
}

func TestExistingPasswordLengthNotValidated(t *testing.T) {
	requests := map[string]any{
		"SignIn":         models.SignIn{Email: "user1@firmisto.local", Password: "user123"},
		"SetupTwoFactor": models.SetupTwoFactor{Password: "user123"},
		"TwoFactorProof": models.TwoFactorProof{Password: "user123", Code: "123456"},
	}

	for name, req := range requests {
		if err := webutil.ValidateStruct(req); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An unknown address must cost a bcrypt comparison too, or the answer time tells which accounts exist.
func TestSignIn_UnknownAddress(t *testing.T) {
	useTestDB(t)
	var compared []string
	prev := comparePasswords
	comparePasswords = func(hash, pwd string) bool {
		compared = append(compared, hash)
		return prev(hash, pwd)
	}
	t.Cleanup(func() { comparePasswords = prev })

	wrongStatus, wrongBody := postJSON(t, SignIn, `{"email":"user1@firmisto.local","password":"Wrong-Passw0rd"}`)
	status, body := postJSON(t, SignIn, `{"email":"nobody@firmisto.local","password":"Wrong-Passw0rd"}`)

	if status != wrongStatus || body != wrongBody {
		t.Errorf("unknown address: %d %s, wrong password: %d %s", status, body, wrongStatus, wrongBody)
	}
	if len(compared) != 2 {
		t.Fatalf("compared %d passwords, want 2", len(compared))
	}
	if cost, err := bcrypt.Cost([]byte(compared[1])); err != nil || cost != password.DefaultCost {
		t.Errorf("unknown address compared a hash of cost %d (%v), want %d", cost, err, password.DefaultCost)
	}
}

// An account without a password, made by sign-in with another service, answers as slowly as a wrong
// password, and stays closed even to whoever knows a text with the hash of the absent user.
func TestSignIn_EmptyPasswordHash(t *testing.T) {
	pool := useTestDB(t)
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET password = '' WHERE id = $1`, testutil.User1.ID); err != nil {
		t.Fatalf("clear the password: %v", err)
	}
	var compared []string
	prev := comparePasswords
	comparePasswords = func(hash, pwd string) bool {
		compared = append(compared, hash)
		return true // as for the text that the hash was made from
	}
	t.Cleanup(func() { comparePasswords = prev })

	status, body := postJSON(t, SignIn, `{"email":"`+testutil.User1.Email+`","password":"anything-1"}`)

	if status != http.StatusBadRequest || !strings.Contains(body, `"code":"invalid_credentials"`) {
		t.Errorf("status = %d, body = %s", status, body)
	}
	if len(compared) != 1 || compared[0] != absentUserHash {
		t.Errorf("compared %q, want the hash of the absent user", compared)
	}
}
