/**
 * The way through the sign-in provider of the server. It leaves the web app and comes back with a
 * code in the fragment of the address.
 */
import { apiUrl } from "@/services/api-base";

/** The page to open after the sign-in: it waits here while the browser is at the provider. */
const REDIRECT_KEY = "oidc_redirect";

export function signInWithProvider(redirect: string | null): void {
  if (redirect) {
    sessionStorage.setItem(REDIRECT_KEY, redirect);
  } else {
    sessionStorage.removeItem(REDIRECT_KEY);
  }
  window.location.assign(apiUrl("/auth/oidc/login"));
}

/** Gives the page once. Pass it through pageAfterSignIn: it is from the storage of the browser. */
export function takeRedirect(): string | null {
  const redirect = sessionStorage.getItem(REDIRECT_KEY);
  sessionStorage.removeItem(REDIRECT_KEY);
  return redirect;
}

/** A signed in person proves again who they are; the way back ends on the security page. */
export function confirmWithProvider(): void {
  window.location.assign(apiUrl("/auth/oidc/login?confirm=1"));
}

/**
 * The request number of a refused way, which the administrator finds in the log. Anybody can write
 * the address, so only what the server makes is shown.
 */
export const requestNumber = (returned: URLSearchParams): string | undefined =>
  /^[A-Z0-9]{4,40}$/.exec(returned.get("request") ?? "")?.[0];
