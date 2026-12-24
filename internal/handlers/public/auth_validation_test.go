package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/utils/webutil"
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
	resp, err := app.Test(req)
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
	const email = "weak@gosign.local"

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
		"SignIn":     models.SignIn{Email: "user1@gosign.local", Password: "user123"},
		"Enable2FA":  models.Enable2FA{Password: "user123"},
		"Disable2FA": models.Disable2FA{Password: "user123", Code: "123456"},
	}

	for name, req := range requests {
		if err := webutil.ValidateStruct(req); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
