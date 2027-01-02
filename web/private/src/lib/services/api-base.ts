/**
 * Single source of truth for the API base URL.
 *
 * The API is on the address of the web app: the server serves both, and in development the Vite
 * server proxies /v1 to it.
 */
export const API_BASE_URL = "/v1";

/** Build a full API URL from an API-relative path like "/templates" or "/auth/signin". */
export function apiUrl(path: string): string {
  return `${API_BASE_URL}${path.startsWith("/") ? path : `/${path}`}`;
}

/** API sub-paths that never require authentication. */
const PUBLIC_PREFIXES = ["/auth/", "/verify/", "/invitations/", "/sign/"];

/** True when the URL points into the protected part of the Firmisto API. */
export function requiresAuth(url: string): boolean {
  if (!url.startsWith(`${API_BASE_URL}/`)) {
    return false;
  }

  const rest = url.slice(API_BASE_URL.length);
  // Everybody with the link sees an invitation, but only a signed-in person accepts it. Likewise the
  // code of 2FA is part of signing in, and the rest of /auth/2fa is the own account.
  if (rest === "/invitations/accept" || (rest.startsWith("/auth/2fa/") && rest !== "/auth/2fa/challenge")) {
    return true;
  }
  return !PUBLIC_PREFIXES.some((prefix) => rest.startsWith(prefix));
}
