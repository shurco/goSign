package api

import (
	"errors"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/oidc"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var errOIDCSecret = webutil.NewError(fiber.StatusBadRequest, webutil.CodeOIDCSecretRequired,
	"Enter the client secret: the saved one is only for the saved address of the provider")

// OIDCSettings are the settings of the sign-in provider as the administrator sees them: the secret
// is never in an answer.
type OIDCSettings struct {
	Issuer          string   `json:"issuer"`
	ClientID        string   `json:"client_id"`
	ClientSecretSet bool     `json:"client_secret_set"`
	ButtonLabel     string   `json:"button_label"`
	AllowedDomains  []string `json:"allowed_domains"`
	AutoCreate      bool     `json:"auto_create"`
	DefaultRole     string   `json:"default_role"`
	OrganizationID  string   `json:"organization_id"`
	TrustEmail      bool     `json:"trust_email"`
	PasswordLogin   bool     `json:"password_login"`
	RedirectURL     string   `json:"redirect_url"` // to register with the provider
}

// UpdateOIDCRequest replaces the settings of the sign-in provider. An empty secret keeps the saved one.
type UpdateOIDCRequest struct {
	Issuer         string   `json:"issuer" validate:"max=500"` // empty: no sign-in through a provider
	ClientID       string   `json:"client_id" validate:"required_with=Issuer,max=255"`
	ClientSecret   string   `json:"client_secret,omitempty" validate:"max=1000"` // write-only
	ButtonLabel    string   `json:"button_label" validate:"required_with=Issuer,max=40"`
	AllowedDomains []string `json:"allowed_domains" validate:"max=100,dive,min=1,max=253,excludes=@"`
	AutoCreate     bool     `json:"auto_create"`
	DefaultRole    string   `json:"default_role" validate:"required,oneof=viewer member admin"`
	OrganizationID string   `json:"organization_id" validate:"required_if=AutoCreate true,omitempty,uuid"`
	TrustEmail     bool     `json:"trust_email"`
	PasswordLogin  *bool    `json:"password_login" validate:"required"` // false: only the administrator of the server
}

// OIDCTestRequest is the address to check.
type OIDCTestRequest struct {
	Issuer string `json:"issuer" validate:"required,max=500"`
}

// GetOIDC returns the settings of the sign-in provider
// @Summary Get sign-in provider settings
// @Description Returns the OpenID Connect settings of the server, without the client secret
// @Tags settings
// @Produce json
// @Success 200 {object} OIDCSettings
// @Failure 403 {object} map[string]any
// @Router /v1/server/settings/oidc [get]
func (h *SettingsHandler) GetOIDC(c fiber.Ctx) error {
	s, err := oidc.Load(c.Context())
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "oidc_settings", &OIDCSettings{
		Issuer: s.Issuer, ClientID: s.ClientID, ClientSecretSet: s.ClientSecret != "", ButtonLabel: s.ButtonLabel,
		AllowedDomains: append([]string{}, s.AllowedDomains...), AutoCreate: s.AutoCreate,
		DefaultRole: string(s.DefaultRole), OrganizationID: s.OrganizationID, TrustEmail: s.TrustEmail,
		PasswordLogin: s.PasswordLogin, RedirectURL: oidc.RedirectURL(),
	})
}

// UpdateOIDC changes the settings of the sign-in provider
// @Summary Update sign-in provider settings
// @Description Replaces the OpenID Connect settings of the server. An empty issuer turns the sign-in through a provider off. The secret is write-only, an empty one keeps the saved one; 400 oidc_secret_required if the issuer changes without a new secret. Password sign-in can be turned off only with a provider and by an administrator who has a password
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateOIDCRequest true "Settings of the provider"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/server/settings/oidc [put]
func (h *SettingsHandler) UpdateOIDC(c fiber.Ctx) error {
	var req UpdateOIDCRequest
	if err := webutil.BindJSON(c, &req, func() {
		req.Issuer, req.ClientID = strings.TrimSpace(req.Issuer), strings.TrimSpace(req.ClientID)
		req.ButtonLabel = strings.TrimSpace(req.ButtonLabel)
		req.AllowedDomains = domains(req.AllowedDomains)
	}); err != nil {
		return err
	}
	if req.Issuer != "" {
		if err := oidc.CheckIssuer(req.Issuer); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}
	}
	if err := h.checkPasswordOff(c, req); err != nil {
		return err
	}
	saved, err := oidc.Load(c.Context())
	if err != nil {
		return err
	}
	// Who enters an organization by signing in is for one who manages it to decide: also when only the
	// domains or the role change, and for administrators only its owner.
	entry := req.AutoCreate && (!saved.AutoCreate || req.Issuer != saved.Issuer || req.OrganizationID != saved.OrganizationID ||
		req.DefaultRole != string(saved.DefaultRole) || req.TrustEmail != saved.TrustEmail ||
		!slices.Equal(req.AllowedDomains, saved.AllowedDomains))
	if req.OrganizationID != "" && (entry || req.OrganizationID != saved.OrganizationID) {
		ownerOnly := entry && req.DefaultRole == string(models.OrganizationRoleAdmin)
		if err := checkOwnOrganization(c, req.OrganizationID, ownerOnly); err != nil {
			return err
		}
	}

	patch := map[string]any{
		"issuer": req.Issuer, "client_id": req.ClientID, "button_label": req.ButtonLabel,
		"allowed_domains": req.AllowedDomains, "auto_create": req.AutoCreate, "default_role": req.DefaultRole,
		"organization_id": req.OrganizationID, "trust_email": req.TrustEmail, "password_login": *req.PasswordLogin,
	}
	if req.ClientSecret != "" {
		patch["client_secret"] = req.ClientSecret
	}
	_, err = h.settingQueries.PatchGlobalSettingIf(c.Context(), oidc.SettingKey, patch, oidc.SettingKey, func(saved map[string]any, hasSecret bool) error {
		// The saved secret goes to the token endpoint of the provider: a new address must not get it.
		if hasSecret && req.ClientSecret == "" && req.Issuer != "" && req.Issuer != utils.GetStringFromMap(saved, "issuer", "") {
			return errOIDCSecret
		}
		return nil
	})
	if errors.Is(err, errOIDCSecret) {
		return errOIDCSecret
	}
	if err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
	}

	log.Info().Str("user_id", authz.From(c).UserID).Str("issuer", req.Issuer).Bool("password_login", *req.PasswordLogin).Msg("Sign-in provider settings updated")

	return webutil.Response(c, fiber.StatusOK, "oidc_settings", map[string]any{"status": "updated"})
}

// checkPasswordOff refuses to turn the sign-in by password off if a broken provider would then lock
// the administrator out.
func (h *SettingsHandler) checkPasswordOff(c fiber.Ctx, req UpdateOIDCRequest) error {
	if *req.PasswordLogin {
		return nil
	}
	if req.Issuer == "" {
		return fiber.NewError(fiber.StatusBadRequest, "Without a provider people sign in with a password")
	}
	user, err := h.userQueries.GetUserByID(c.Context(), authz.From(c).UserID)
	if err != nil {
		return err
	}
	if user.Password == "" {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodePasswordNotSet, "Set a password first: it is the way in when the provider does not work")
	}
	return nil
}

// checkOwnOrganization answers 404 for an organization that the administrator does not manage: new
// people enter it, and the administrator of the server does not decide about other organizations.
// With ownerOnly, an administrator of the organization gets 403.
func checkOwnOrganization(c fiber.Ctx, orgID string, ownerOnly bool) error {
	p := authz.From(c)
	own, err := queries.NewOrganizationQueries(queries.DB.Pool).GetUserOrganizations(c.Context(), p.OrgID, p.UserID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(own, func(o models.UserOrganization) bool { return o.ID == orgID })
	switch {
	case i < 0 || own[i].Role != models.OrganizationRoleOwner && own[i].Role != models.OrganizationRoleAdmin:
		return fiber.NewError(fiber.StatusNotFound, "Organization not found")
	case ownerOnly && own[i].Role != models.OrganizationRoleOwner:
		return fiber.NewError(fiber.StatusForbidden, "Only the owner of the organization can let administrators in")
	}
	return nil
}

// domains are the domains of addresses as they are compared: lower case, without @, each once.
func domains(given []string) []string {
	cleaned := []string{}
	for _, domain := range given {
		domain = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "@"))
		if domain != "" && !slices.Contains(cleaned, domain) {
			cleaned = append(cleaned, domain)
		}
	}
	return cleaned
}

// TestOIDC reads the provider by its address
// @Summary Check the sign-in provider
// @Description Reads the description of the provider at the issuer and saves nothing. The client secret is not checked. 400 oidc_unreachable with data.error
// @Tags settings
// @Accept json
// @Produce json
// @Param body body OIDCTestRequest true "The address of the provider"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Router /v1/server/settings/oidc/test [post]
func (h *SettingsHandler) TestOIDC(c fiber.Ctx) error {
	var req OIDCTestRequest
	if err := webutil.BindJSON(c, &req, func() { req.Issuer = strings.TrimSpace(req.Issuer) }); err != nil {
		return err
	}
	err := oidc.CheckIssuer(req.Issuer)
	if err == nil {
		_, _, err = oidc.Discover(c.Context(), req.Issuer)
	}
	if err != nil {
		reason := err.Error()
		return webutil.NewErrorData(fiber.StatusBadRequest, webutil.CodeOIDCUnreachable, "The provider cannot be read",
			map[string]any{"error": strings.ToValidUTF8(reason[:min(len(reason), 300)], "")})
	}
	return webutil.Response(c, fiber.StatusOK, "test_oidc", map[string]any{"status": "success"})
}
