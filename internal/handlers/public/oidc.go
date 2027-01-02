package handlers

import (
	"crypto/rand"
	"errors"
	"net/url"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/oidc"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/session"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// The codes that a failed way back gives to the web app, which has the texts.
const (
	oidcFailed             = "failed"
	oidcEmailUnverified    = "email_unverified"
	oidcInvitationRequired = "invitation_required"
	oidcNoAuthTime         = "no_auth_time"
)

// AuthMethods tells the sign-in page how people sign in on this server.
func AuthMethods(c fiber.Ctx) error {
	settings, err := oidc.Load(c.Context())
	if err != nil {
		return err
	}
	mode, err := queries.DB.Registration(c.Context())
	if err != nil {
		return err
	}
	methods := models.AuthMethods{Password: settings.PasswordAllowed(false), Registration: mode == queries.RegistrationOpen}
	if settings.Enabled() {
		methods.OIDC = &models.AuthProvider{Label: settings.ButtonLabel}
	}
	return webutil.Response(c, fiber.StatusOK, "auth_methods", methods)
}

// OIDCLogin sends the browser to the provider. What is needed to check the way back stays here for
// ten minutes, works once and is bound to this browser by a cookie. With confirm, a signed in person
// proves again who they are.
func OIDCLogin(c fiber.Ctx) error {
	ctx := c.Context()
	settings, err := oidc.Load(ctx)
	if err != nil {
		return err
	}
	confirm := c.Query("confirm") != ""
	if !settings.Enabled() {
		return refuseOIDC(c, confirm, oidcFailed, errors.New("no provider is set up"))
	}

	state, binding := rand.Text(), rand.Text()
	pending := oidcState{
		Flow:    oidc.Flow{Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(), Confirm: confirm},
		Browser: sha256Hex(binding),
	}
	address, err := settings.AuthURL(ctx, state, pending.Flow)
	if err != nil {
		return refuseOIDC(c, confirm, oidcFailed, err)
	}
	if err := putRecord(oidcStateKey(state), pending, oidcStateTTL); err != nil {
		return err
	}
	setBrowserCookie(c, binding)
	return c.Redirect().Status(fiber.StatusSeeOther).To(address)
}

// OIDCCallback is where the provider sends the browser back. It opens no session: the web app gets a
// code that works once, in the fragment of its address, where no server log sees it.
func OIDCCallback(c fiber.Ctx) error {
	ctx := c.Context()
	key := oidcStateKey(c.Query("state"))
	var pending oidcState
	found, err := readRecord(key, &pending)
	if err != nil {
		return err
	}
	// The browser is checked first: another one must not use up the way of this one.
	if !found || !fromBrowser(c, pending.Browser) {
		return refuseOIDC(c, false, oidcFailed, errors.New("the state is unknown, used, expired or of another browser"))
	}
	confirm := pending.Flow.Confirm
	claimed, err := claimRecord(ctx, key)
	if err != nil {
		return err
	}
	if !claimed {
		return refuseOIDC(c, confirm, oidcFailed, errors.New("the state is used"))
	}
	if reason := c.Query("error"); reason != "" {
		return refuseOIDC(c, confirm, oidcFailed, errors.New("the provider answered "+reason+": "+c.Query("error_description")))
	}

	settings, err := oidc.Load(ctx)
	if err != nil {
		return err
	}
	if !settings.Enabled() {
		return refuseOIDC(c, confirm, oidcFailed, errors.New("no provider is set up"))
	}
	identity, err := settings.Identify(ctx, pending.Flow, c.Query("code"))
	if errors.Is(err, oidc.ErrNoAuthTime) {
		return refuseOIDC(c, confirm, oidcNoAuthTime, err)
	}
	if err != nil {
		return refuseOIDC(c, confirm, oidcFailed, err)
	}

	var user *queries.UserRecord
	if confirm {
		// A confirmation neither links nor creates anybody.
		user, err = queries.DB.UserByIdentity(ctx, identity.Issuer, identity.Subject)
	} else {
		user, err = oidcUser(ctx, settings, identity)
	}
	switch {
	case errors.Is(err, errOIDCEmailUnverified):
		return refuseOIDC(c, confirm, oidcEmailUnverified, err)
	case errors.Is(err, errOIDCInvitationRequired):
		return refuseOIDC(c, confirm, oidcInvitationRequired, err)
	case err != nil:
		return refuseOIDC(c, confirm, oidcFailed, err)
	}

	proof := oidcProof{UserID: user.ID, Proof: passwordProof(user.Password), Browser: pending.Browser, Confirm: confirm}
	code := rand.Text()
	page, ttl := "/auth/callback#code=", oidcCodeTTL
	if confirm {
		// The person still has to type the code of 2FA.
		page, ttl = "/settings/security#oidc=", oidcConfirmTTL
	}
	if err := putRecord(oidcCodeKey(code), proof, ttl); err != nil {
		return err
	}
	return c.Redirect().Status(fiber.StatusSeeOther).To(config.Data().AppLink(page + code))
}

// refuseOIDC sends the browser back to the web app with a code for the text. The reason is only in
// the log, next to the number that the person sees.
func refuseOIDC(c fiber.Ctx, confirm bool, code string, reason error) error {
	request := rand.Text()[:8]
	logging.Log.Warn().Err(reason).Str("request", request).Str("ip", c.IP()).Msg("Sign-in with the provider failed")
	page := "/auth/callback#"
	if confirm {
		page = "/settings/security#"
	}
	fragment := url.Values{"error": {code}, "request": {request}}
	return c.Redirect().Status(fiber.StatusSeeOther).To(config.Data().AppLink(page + fragment.Encode()))
}

// OIDCExchange turns the code of the way back into a session, for the browser that has started the
// way. With 2FA on it answers with a challenge, as a sign-in with a password does.
func OIDCExchange(c fiber.Ctx) error {
	request := &models.OIDCExchange{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	ctx := c.Context()
	key := oidcCodeKey(request.Code)
	var proof oidcProof
	found, err := readRecord(key, &proof)
	if err != nil {
		return err
	}
	if !found || proof.Confirm || !fromBrowser(c, proof.Browser) {
		return errSignInExpired
	}
	claimed, err := claimRecord(ctx, key)
	if err != nil {
		return err
	}
	if !claimed {
		return errSignInExpired
	}
	setBrowserCookie(c, "")

	user, err := queries.DB.GetUserByID(ctx, proof.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errSignInExpired
	}
	if err != nil {
		return err
	}
	if passwordProof(user.Password) != proof.Proof {
		return errSignInExpired
	}
	if user.OTPEnabled {
		return respondWithChallenge(c, user, session.OIDC)
	}
	return openSession(c, user, session.OIDC)
}
