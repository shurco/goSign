package server

import (
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// A new password that everybody tries first is refused wherever a password is set.
func TestAuth_CommonPassword(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")

	app.assert(t, auth{}, http.MethodPost, "/v1/auth/signup",
		`{"email":"new@example.com","password":"Password","first_name":"New","last_name":"User"}`, http.StatusBadRequest, "password_too_common")
	assertAnswer(t, "reset", app.resetPassword(t, resetLink(t, testutil.User1.ID), "iloveyou"), http.StatusBadRequest, "password_too_common")
	app.assert(t, s.auth(), http.MethodPost, "/v1/users/me/password",
		`{"current_password":"user123","new_password":"12345678"}`, http.StatusBadRequest, "password_too_common")
}
