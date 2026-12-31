import { t, te } from "@/i18n/index.svelte";
import { ApiError, refusalText } from "@/services/api";

/**
 * What to tell the user about an error, in their language, by the `code` of the answer. The message
 * of the server is never shown; a screen that needs a detail takes it from `error.data`.
 */
export function errorText(error: unknown): string {
  if (!(error instanceof ApiError)) {
    // fetch throws a TypeError when it gets no answer
    return t(error instanceof TypeError ? "errors.network" : "errors.generic");
  }
  const code = error.code ?? "";
  const key = code.startsWith("pdf_") ? `templates.pdfErrors.${code}` : `apiErrors.${code}`;
  // api.ts has already translated the refusals that any request can meet: a role and a limit.
  return refusalText(error, te(key) ? t(key, error.data) : t("errors.generic"));
}
