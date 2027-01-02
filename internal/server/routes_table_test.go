package server

import (
	"net/http"

	"github.com/shurco/firmisto/internal/authz"
)

// route is one private route of the app. In a path and a body {template} is the id of an object:
// the names are in standObjects and stand.fill of routes_stand_test.go.
type route struct {
	method, path string
	action       authz.Action // by the matrix of rights, never copied from the code
	body         string       // valid, or a 400 would hide a missing check
}

// rights repeats the table in docs/API_AUTHENTICATION.md, so that a mistake in internal/authz/policy.go is seen.
// authz.AdminManage has no route: it depends on the role in the body, see TestMembers_Rights.
var rights = map[authz.Action]string{
	authz.TemplateRead:       "viewer member admin owner key",
	authz.DocumentRead:       "viewer member admin owner key",
	authz.OrgRead:            "viewer member admin owner key",
	authz.MemberRead:         "viewer member admin owner key",
	authz.TemplateWrite:      "member admin owner key",
	authz.DocumentWrite:      "member admin owner key",
	authz.WebhookManage:      "admin owner key",
	authz.BrandManage:        "admin owner key",
	authz.MailTemplateManage: "admin owner key",
	authz.OrgUpdate:          "admin owner",
	authz.MemberManage:       "admin owner",
	authz.APIKeyManage:       "admin owner",
	authz.SigningKeyManage:   "admin owner",
	authz.ExportManage:       "admin owner key",
	authz.OrgDelete:          "owner",
	authz.OrgTransfer:        "owner",
	authz.AdminManage:        "owner",
	authz.BatchWrite:         "member admin owner key",
	authz.EmbedManage:        "admin owner",
	authz.ProfileManage:      "viewer member admin owner",
	authz.ServerManage:       "", // only the administrator of the server
}

// privateRoutes is every route that needs a sign-in. A new route gets a row here: the tests
// in routes_test.go then check its sign-in, its rights and foreign and broken ids.
var privateRoutes = []route{
	// The person.
	{http.MethodGet, "/v1/users/me", authz.ProfileManage, ""},
	{http.MethodPatch, "/v1/users/me", authz.ProfileManage, `{"first_name":"New"}`},
	{http.MethodPost, "/v1/users/me/password", authz.ProfileManage, `{"current_password":"user123","new_password":"` + newPassword + `"}`},
	{http.MethodPost, "/v1/users/me/email", authz.ProfileManage, `{"password":"user123","new_email":"new-{mark}@example.com"}`},
	{http.MethodGet, "/v1/users/me/sessions", authz.ProfileManage, ""},
	{http.MethodDelete, "/v1/users/me/sessions", authz.ProfileManage, ""},
	{http.MethodDelete, "/v1/users/me/sessions/{session}", authz.ProfileManage, ""},
	{http.MethodPost, "/v1/auth/2fa/setup", authz.ProfileManage, `{"password":"user123"}`},
	{http.MethodPost, "/v1/auth/2fa/enable", authz.ProfileManage, `{"password":"user123","code":"{code}"}`},
	{http.MethodPost, "/v1/auth/2fa/disable", authz.ProfileManage, `{"password":"user123","code":"{code}"}`},
	{http.MethodPost, "/v1/auth/2fa/recovery-codes", authz.ProfileManage, `{"password":"user123","code":"{code}"}`},
	{http.MethodPost, "/v1/invitations/accept", authz.ProfileManage, `{"token":"{token}"}`},

	// Organizations and members.
	{http.MethodGet, "/v1/organizations", authz.ProfileManage, ""},
	{http.MethodPost, "/v1/organizations", authz.ProfileManage, `{"name":"New"}`},
	{http.MethodPost, "/v1/organizations/{organization}/switch", authz.ProfileManage, ""},
	{http.MethodGet, "/v1/organizations/{organization}", authz.OrgRead, ""},
	{http.MethodPut, "/v1/organizations/{organization}", authz.OrgUpdate, `{"name":"New"}`},
	{http.MethodDelete, "/v1/organizations/{organization}", authz.OrgDelete, ""},
	{http.MethodGet, "/v1/members", authz.MemberRead, ""},
	{http.MethodPut, "/v1/members/{membership}", authz.MemberManage, `{"role":"member"}`},
	{http.MethodDelete, "/v1/members/{membership}", authz.MemberManage, ""},
	{http.MethodPost, "/v1/members/transfer", authz.OrgTransfer, `{"member_id":"{membership}"}`},
	{http.MethodPost, "/v1/members/leave", authz.ProfileManage, ""},
	{http.MethodGet, "/v1/members/invitations", authz.MemberManage, ""},
	{http.MethodPost, "/v1/members/invitations", authz.MemberManage, `{"email":"user2@firmisto.local","role":"member"}`},
	{http.MethodDelete, "/v1/members/invitations/{invitation}", authz.MemberManage, ""},

	// Templates.
	{http.MethodGet, "/v1/templates", authz.TemplateRead, ""},
	{http.MethodPost, "/v1/templates", authz.TemplateWrite, `{"name":"New"}`},
	{http.MethodGet, "/v1/templates/{template}", authz.TemplateRead, ""},
	{http.MethodPut, "/v1/templates/{template}", authz.TemplateWrite, `{"name":"New"}`},
	{http.MethodDelete, "/v1/templates/{template}", authz.TemplateWrite, ""},
	{http.MethodPost, "/v1/templates/{template}/copy", authz.TemplateWrite, `{"name":"New"}`},
	{http.MethodPut, "/v1/templates/{template}/move", authz.TemplateWrite, `{"folder_id":"{folder}"}`},
	{http.MethodPost, "/v1/templates/{template}/from-file", authz.TemplateWrite, "{pdfform}"},
	{http.MethodPost, "/v1/templates/{template}/pages", authz.TemplateWrite, "{pdfform}"},
	{http.MethodPost, "/v1/templates/{template}/conditions/validate", authz.TemplateWrite, `{"fields":[]}`},
	{http.MethodPost, "/v1/templates/from-file", authz.TemplateWrite, "{pdfform}"},
	{http.MethodGet, "/v1/templates/folders", authz.TemplateRead, ""},
	{http.MethodPost, "/v1/templates/folders", authz.TemplateWrite, `{"name":"New"}`},
	{http.MethodPut, "/v1/templates/folders/{folder}", authz.TemplateWrite, `{"name":"New"}`},
	{http.MethodDelete, "/v1/templates/folders/{folder}", authz.TemplateWrite, ""},
	{http.MethodPost, "/v1/templates/favorites", authz.ProfileManage, `{"template_id":"{template}"}`},
	{http.MethodDelete, "/v1/templates/favorites/{template}", authz.ProfileManage, ""},

	// Pictures of pages. An address with a signature needs no sign-in, see TestFiles_SignedURL.
	{http.MethodGet, "/v1/files/{page}?variant=thumb", authz.TemplateRead, ""},

	// Documents and signers.
	{http.MethodGet, "/v1/documents", authz.DocumentRead, ""},
	{http.MethodPost, "/v1/documents", authz.DocumentWrite, `{"template_id":"{template}","signers":[{"role_id":"first","name":"New","delivery":"link"}]}`},
	{http.MethodGet, "/v1/documents/{document}", authz.DocumentRead, ""},
	{http.MethodPatch, "/v1/documents/{draft}", authz.DocumentWrite, `{"title":"New"}`},
	{http.MethodPost, "/v1/documents/{draft}/send", authz.DocumentWrite, ""},
	{http.MethodPost, "/v1/documents/{document}/void", authz.DocumentWrite, `{"reason":"New"}`},
	{http.MethodPost, "/v1/documents/{document}/remind", authz.DocumentWrite, `{"signer_ids":["{signer}"]}`},
	{http.MethodPost, "/v1/documents/{document}/seal", authz.DocumentWrite, ""},
	{http.MethodGet, "/v1/documents/{document}/file", authz.DocumentRead, ""},
	{http.MethodGet, "/v1/documents/{document}/events", authz.DocumentRead, ""},
	{http.MethodGet, "/v1/documents/{document}/signers", authz.DocumentRead, ""},
	{http.MethodPatch, "/v1/documents/{document}/signers/{signer}", authz.DocumentWrite, `{"name":"New","email":"new@example.com"}`},
	{http.MethodPost, "/v1/documents/{document}/signers/{signer}/link", authz.DocumentWrite, ""},
	{http.MethodGet, "/v1/stats", authz.DocumentRead, ""},
	{http.MethodGet, "/v1/events", authz.DocumentRead, ""},

	// Exports of the archive.
	{http.MethodGet, "/v1/exports", authz.ExportManage, ""},
	{http.MethodPost, "/v1/exports", authz.ExportManage, `{"states":["completed"]}`},
	{http.MethodGet, "/v1/exports/{export}", authz.ExportManage, ""},
	{http.MethodDelete, "/v1/exports/{export}", authz.ExportManage, ""},
	// Bulk sends. A foreign template is in TestBatch_ForeignOrg404: the id is inside the form.
	{http.MethodGet, "/v1/batches", authz.BatchWrite, ""},
	{http.MethodPost, "/v1/batches", authz.BatchWrite, "{csvform}"},
	{http.MethodGet, "/v1/batches/{batch}", authz.BatchWrite, ""},
	{http.MethodPut, "/v1/batches/{batch}/mapping", authz.BatchWrite, "{mapping}"},
	{http.MethodGet, "/v1/batches/{batch}/rows", authz.BatchWrite, ""},
	{http.MethodPost, "/v1/batches/{batch}/start", authz.BatchWrite, ""},
	{http.MethodPost, "/v1/batches/{batch}/cancel", authz.BatchWrite, ""},
	{http.MethodGet, "/v1/batches/{batch}/result.csv", authz.BatchWrite, ""},

	// Settings of the organization.
	{http.MethodGet, "/v1/settings/api", authz.APIKeyManage, ""},
	{http.MethodPost, "/v1/settings/api", authz.APIKeyManage, `{"name":"New"}`},
	{http.MethodPatch, "/v1/settings/api/{key}", authz.APIKeyManage, `{"enabled":false}`},
	{http.MethodDelete, "/v1/settings/api/{key}", authz.APIKeyManage, ""},
	{http.MethodGet, "/v1/settings/signing-keys", authz.SigningKeyManage, ""},
	{http.MethodPost, "/v1/settings/signing-keys/generate", authz.SigningKeyManage, ""},
	{http.MethodPost, "/v1/settings/signing-keys/import", authz.SigningKeyManage, "{keyfile}"},
	{http.MethodPost, "/v1/settings/signing-keys/{signing}/activate", authz.SigningKeyManage, ""},
	{http.MethodGet, "/v1/settings/signing-keys/{signing}/certificate", authz.SigningKeyManage, ""},
	{http.MethodGet, "/v1/settings/webhooks", authz.WebhookManage, ""},
	{http.MethodPost, "/v1/settings/webhooks", authz.WebhookManage, `{"url":"https://new.example","events":["*"]}`},
	{http.MethodGet, "/v1/settings/webhooks/{webhook}", authz.WebhookManage, ""},
	{http.MethodPut, "/v1/settings/webhooks/{webhook}", authz.WebhookManage, `{"url":"https://new.example","events":["*"]}`},
	{http.MethodDelete, "/v1/settings/webhooks/{webhook}", authz.WebhookManage, ""},
	{http.MethodGet, "/v1/settings/documents", authz.OrgRead, ""},
	{http.MethodPut, "/v1/settings/documents", authz.OrgUpdate, `{"expire_days":1,"reminder_days":[]}`},
	{http.MethodGet, "/v1/settings/embed", authz.EmbedManage, ""},
	{http.MethodPut, "/v1/settings/embed", authz.EmbedManage, `{"origins":["https://new.example"]}`},
	{http.MethodGet, "/v1/settings/webhooks/{webhook}/deliveries", authz.WebhookManage, ""},
	{http.MethodGet, "/v1/settings/webhooks/{webhook}/deliveries/{delivery}", authz.WebhookManage, ""},
	{http.MethodPost, "/v1/settings/webhooks/{webhook}/deliveries/{delivery}/replay", authz.WebhookManage, ""},
	{http.MethodPost, "/v1/settings/webhooks/{webhook}/replay", authz.WebhookManage, `{"since":"2026-01-01T00:00:00Z"}`},
	{http.MethodPost, "/v1/settings/webhooks/{webhook}/test", authz.WebhookManage, ""},
	{http.MethodPost, "/v1/settings/webhooks/{webhook}/rotate-secret", authz.WebhookManage, ""},
	{http.MethodGet, "/v1/settings/branding", authz.BrandManage, ""},
	{http.MethodPut, "/v1/settings/branding", authz.BrandManage, `{"branding":{"name":"New"}}`},
	{http.MethodPut, "/v1/settings/branding/logo", authz.BrandManage, "{logoform}"},
	{http.MethodDelete, "/v1/settings/branding/logo", authz.BrandManage, ""},
	{http.MethodGet, "/v1/settings/email/templates", authz.MailTemplateManage, ""},
	{http.MethodGet, "/v1/settings/email/templates/{mail}", authz.MailTemplateManage, ""},
	{http.MethodPut, "/v1/settings/email/templates/{mail}", authz.MailTemplateManage, `{"subject":"New","content":"{letter}"}`},
	{http.MethodDelete, "/v1/settings/email/templates/{mail}", authz.MailTemplateManage, ""},
	{http.MethodGet, "/v1/settings/i18n/locales", authz.OrgRead, ""},

	// The server.
	{http.MethodGet, "/v1/server/jobs", authz.ServerManage, ""},
	{http.MethodPost, "/v1/server/jobs/{job}/retry", authz.ServerManage, ""},
	{http.MethodGet, "/v1/server/status", authz.ServerManage, ""},
	{http.MethodGet, "/v1/server/settings", authz.ServerManage, ""},
	{http.MethodGet, "/v1/server/settings/registration", authz.ServerManage, ""},
	{http.MethodPut, "/v1/server/settings/registration", authz.ServerManage, `{"mode":"invite"}`},
	{http.MethodGet, "/v1/server/settings/oidc", authz.ServerManage, ""},
	{http.MethodPut, "/v1/server/settings/oidc", authz.ServerManage, `{"default_role":"member","password_login":true}`},
	{http.MethodPost, "/v1/server/settings/oidc/test", authz.ServerManage, `{"issuer":"http://127.0.0.1:1"}`},
	{http.MethodPut, "/v1/server/settings/email", authz.ServerManage, `{"smtp_host":"127.0.0.1","smtp_port":"1"}`},
	{http.MethodPut, "/v1/server/settings/sms", authz.ServerManage, `{"twilio_enabled":false}`},
	{http.MethodPut, "/v1/server/settings/storage", authz.ServerManage, `{"provider":"local"}`},
	{http.MethodPut, "/v1/server/settings/geolocation", authz.ServerManage, `{"maxmind_license_key":"route-key"}`},
	{http.MethodGet, "/v1/server/settings/tsa", authz.ServerManage, ""},
	{http.MethodPut, "/v1/server/settings/tsa", authz.ServerManage, `{"url":"http://127.0.0.1:1"}`},
	{http.MethodDelete, "/v1/server/settings/geolocation/maxmind-key", authz.ServerManage, ""},
	{http.MethodPost, "/v1/server/settings/email/test", authz.ServerManage, `{"smtp_host":"127.0.0.1","smtp_port":"1","smtp_auth":"none","from_email":"a@example.com","to_email":"b@example.com"}`},
	{http.MethodPost, "/v1/server/settings/sms/test", authz.ServerManage, `{"to_phone":"+10000000000"}`},
	{http.MethodPost, "/v1/server/settings/storage/test", authz.ServerManage, `{"provider":"local"}`},
	{http.MethodPost, "/v1/server/settings/geolocation/download", authz.ServerManage, `{}`},
}

// refusedByEnvironment is the answer of a route that the tests cannot serve: it comes after
// every check of the request, so the request is a valid one.
var refusedByEnvironment = map[string]string{
	// The webhook of the stand is switched off, see TestReplay_SameEventID for one that is on.
	"POST /v1/settings/webhooks/{webhook}/deliveries/{delivery}/replay": "webhook_disabled",
	"POST /v1/settings/webhooks/{webhook}/replay":                       "webhook_disabled",
	"POST /v1/settings/webhooks/{webhook}/test":                         "webhook_disabled",
	"GET /v1/documents/{document}/file":                                 "file_not_ready",                 // TestDocuments_File has a finished one
	"POST /v1/documents/{document}/seal":                                "file_not_ready",                 // TestSeal_OneFile has a completed one
	"POST /v1/server/settings/oidc/test":                                "oidc_unreachable",               // nothing listens there
	"POST /v1/server/settings/email/test":                               "Failed to send test email",      // no mail server
	"POST /v1/server/settings/sms/test":                                 "SMS provider is not configured", // no account
	"POST /v1/server/settings/geolocation/download":                     "Worker is not available",
	"POST /v1/auth/2fa/disable":                                         "2FA is not enabled", // the users of a stand sign in without a code
	"POST /v1/auth/2fa/recovery-codes":                                  "2FA is not enabled",
}

// publicRoutes is every route without a sign-in, and the reason. USE is a handler that is
// mounted on a prefix, for example a folder with files.
var publicRoutes = map[string]string{
	"GET /health":          "monitoring has no account",
	"GET /v1/openapi.json": "the description of the API has nothing of an organization",
	"USE /embed":           "the limit of requests of the signing page, which the web app answers",

	"POST /v1/auth/signup":          "there is no account yet",
	"POST /v1/auth/setup":           "the token from the log of a server without users is the proof",
	"POST /v1/auth/signin":          "the password is the proof",
	"POST /v1/auth/2fa/challenge":   "the challenge of a right password is the proof, with the code",
	"POST /v1/auth/refresh":         "the refresh token is the proof",
	"POST /v1/auth/signout":         "the refresh token is the proof, the access token may have expired",
	"POST /v1/auth/verify-email":    "the token from the email is the proof",
	"POST /v1/auth/change-email":    "the token from the email is the proof, the link may be opened in another browser",
	"POST /v1/auth/password/forgot": "the person cannot sign in",
	"POST /v1/auth/password/reset":  "the token from the email is the proof",
	"GET /v1/auth/methods":          "the sign-in page asks how to sign in",
	"GET /v1/auth/oidc/login":       "the way to sign in",
	"GET /v1/auth/oidc/callback":    "the way to sign in: the state and the cookie of the browser are the proof",
	"POST /v1/auth/oidc/exchange":   "the code of the way back and the cookie of the browser are the proof",

	"POST /v1/invitations/preview": "the token from the email is the proof, the person may have no account",
	"POST /v1/verify/pdf":          "checks the file of the sender, and tells of ours only to who has the finished file",

	"GET /v1/verify/documents/{document}": "the QR code on paper has no sign-in, the answer has no names",

	"GET /v1/sign/{token}":           "a signer has no account, the token is the proof",
	"PUT /v1/sign/{token}/draft":     "a signer has no account, the token is the proof",
	"POST /v1/sign/{token}/identify": "a signer has no account, the token is the proof",
	"POST /v1/sign/{token}/open":     "a signer has no account, the token is the proof",
	"POST /v1/sign/{token}/complete": "a signer has no account, the token is the proof",
	"POST /v1/sign/{token}/decline":  "a signer has no account, the token is the proof",
	"GET /v1/sign/{token}/file":      "a signer has no account, the token is the proof",
	"POST /v1/sign/{token}/files":    "a signer has no account, the token is the proof",
	"GET /v1/sign/{token}/document":  "a signer has no account, the token is the proof",
	"GET /v1/sign/{token}/logo":      "a signer has no account, the token is the proof",
}
