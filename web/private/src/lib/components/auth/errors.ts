import { t } from "@/i18n/index.svelte";
import { ApiError, refusalText } from "@/services/api";

/** The codes of pkg/utils/webutil/codes.go that the screens of a person without a session explain */
const TEXTS: Record<string, string> = {
  invalid_credentials: "account.wrongCredentials",
  invalid_2fa_code: "account.wrongCode",
  email_not_configured: "account.emailNotConfigured",
  email_taken: "account.emailTaken",
  password_too_common: "apiErrors.password_too_common",
  sign_in_expired: "apiErrors.sign_in_expired"
};

/** What to tell about a refused request of these screens, in the language of the user */
export function authErrorText(error: unknown): string {
  if (error instanceof ApiError) {
    const key = TEXTS[error.code ?? ""];
    if (key) {
      return t(key);
    }
    // The message says when to try again, also when a proxy has refused without a code.
    if (error.status === 429) {
      return error.message;
    }
  }
  return refusalText(error, t("auth.linkFailed"));
}
