package webutil

import "github.com/gofiber/fiber/v3"

// Codes of error answers. A client tells the errors apart by the code, not by the message.
const (
	CodeUnauthorized            = "unauthorized"
	CodeSessionRevoked          = "session_revoked"
	CodeForbidden               = "forbidden"
	CodeNotFound                = "not_found"
	CodeValidationFailed        = "validation_failed"
	CodeInternal                = "internal"
	CodeInvalidCredentials      = "invalid_credentials"
	CodeInvalid2FACode          = "invalid_2fa_code"
	CodeEmailNotVerified        = "email_not_verified"
	CodeEmailNotConfigured      = "email_not_configured"
	CodeEmailTaken              = "email_taken"
	CodeSetupRequired           = "setup_required"      // the server has no users yet
	CodeRegistrationClosed      = "registration_closed" // only an invitation lets a new person in
	CodeTokenInvalid            = "token_invalid"
	CodeInvitationInvalid       = "invitation_invalid"
	CodeInvitationEmailMismatch = "invitation_email_mismatch"
	CodeAlreadyMember           = "already_member"
	CodeLastOwner               = "last_owner"
	CodePersonalOrganization    = "personal_organization"
	CodeCurrentPasswordInvalid  = "current_password_invalid"
	CodePasswordNotSet          = "password_not_set"
	CodePasswordTooCommon       = "password_too_common"
	CodeSignInExpired           = "sign_in_expired"      // the challenge of the second step is over
	CodeOIDCConfirmExpired      = "oidc_confirm_expired" // the confirmation through the sign-in provider is over
	CodeOIDCSecretRequired      = "oidc_secret_required"
	CodeOIDCUnreachable         = "oidc_unreachable" // data.error has what went wrong
	CodeWebhookURLForbidden     = "webhook_url_forbidden"
	CodeWebhookDisabled         = "webhook_disabled"
	CodeSMTPAuthInsecure        = "smtp_auth_insecure"
	CodeSMTPPasswordRequired    = "smtp_password_required"
	CodeSMTPFailed              = "smtp_failed"
	CodeEmailTemplateInvalid    = "email_template_invalid"
	CodeEmailTemplateProtected  = "email_template_protected"
	CodeFieldsInvalid           = "fields_invalid" // data.fields has a text for each field
	CodeNotSent                 = "not_sent"
	CodeAlreadySent             = "already_sent"
	CodeDraftChanged            = "draft_changed"
	CodeTemplateChanged         = "template_changed"
	CodeCompleted               = "completed"
	CodeDeclined                = "declined"
	CodeExpired                 = "expired"
	CodeVoided                  = "voided"
	CodeNotYourTurn             = "not_your_turn"
	CodeAlreadySigned           = "already_signed"
	CodeAlreadyIdentified       = "already_identified"
	CodeConsentRequired         = "consent_required"
	CodeNameRequired            = "name_required"
	CodeTooSoon                 = "too_soon"
	CodeSignerNoEmail           = "signer_no_email"
	CodeFileNotReady            = "file_not_ready"
	CodeSealFailed              = "seal_failed"
	CodeJobNotDead              = "job_not_dead"
	CodeStorageSecretRequired   = "storage_secret_required"
	CodeStorageFailed           = "storage_failed"
	CodeTSAPasswordRequired     = "tsa_password_required"
	CodeSigningKeyExpired       = "signing_key_expired"
	CodeKeyFileInvalid          = "key_file_invalid"
	CodeKeyPasswordWrong        = "key_password_wrong"
	CodeKeyMissing              = "key_missing"
	CodeKeyTooWeak              = "key_too_weak"
	CodeLogoInvalid             = "logo_invalid"
	CodeCertExpired             = "certificate_expired"
	CodeCertNotYetValid         = "certificate_not_yet_valid"
	CodeCertNotForSigning       = "certificate_not_for_signing"
	CodeRateLimited             = "rate_limited"
	CodeIdempotencyKeyReused    = "idempotency_key_reused"
	CodeIdempotencyInProgress   = "idempotency_in_progress"
	CodeExportInProgress        = "export_in_progress"
	CodeExportLimit             = "export_limit"
	CodeCSVInvalid              = "csv_invalid"
	CodeCSVEncoding             = "csv_encoding"  // data.encodings has the ones to choose from
	CodeBatchState              = "batch_state"   // data.state has the state of the bulk send
	CodeBatchRunning            = "batch_running" // data.id and data.file_name have the one that is being sent
	CodeBatchErased             = "batch_erased"  // the data of the rows is gone, nothing can be sent

	// CodeTagsInvalid means that the text of a file has tags that cannot become fields, data.problems lists them.
	CodeTagsInvalid = "tags_invalid"

	// Refusals of an uploaded PDF.
	CodePDFEncrypted              = "pdf_encrypted"
	CodePDFSigned                 = "pdf_signed"
	CodePDFXFA                    = "pdf_xfa"
	CodePDFDamaged                = "pdf_damaged"
	CodePDFTooLarge               = "pdf_too_large"
	CodePDFTooManyPages           = "pdf_too_many_pages"
	CodePDFValueWithoutAppearance = "pdf_value_without_appearance" // data.field has the name of the field
	CodePDFActiveContent          = "pdf_active_content"
	CodePDFHiddenLayers           = "pdf_hidden_layers"
)

// statusCode is the code of an error answer for which no code was chosen.
func statusCode(status int) string {
	switch {
	case status == fiber.StatusUnauthorized:
		return CodeUnauthorized
	case status == fiber.StatusForbidden:
		return CodeForbidden
	case status == fiber.StatusNotFound:
		return CodeNotFound
	case status >= fiber.StatusInternalServerError:
		return CodeInternal
	default:
		return CodeValidationFailed
	}
}
