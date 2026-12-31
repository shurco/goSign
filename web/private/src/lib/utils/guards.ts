import { redirect } from "@sveltejs/kit";

/**
 * The page to return to after signing in, from the `redirect` parameter of the address. Only a
 * path of this application: "//host" and "/\host" lead to another site, and a browser drops tabs
 * and line breaks from an address, so control characters are refused too.
 */
export function safeRedirect(value: string | null): string | null {
  return value && /^\/(?![/\\])\P{Cc}*$/u.test(value) ? value : null;
}

/**
 * Client-side auth guard (the app runs with ssr=false, so load functions
 * always execute in the browser). Mirrors the previous router.beforeEach.
 */
export function requireAuth(fullPath: string): void {
  const token = localStorage.getItem("access_token");
  if (!token) {
    redirect(307, `/auth/signin?redirect=${encodeURIComponent(fullPath)}`);
  }
}

/** Redirect authenticated users away from signin/signup pages. */
export function redirectIfAuthenticated(): void {
  const token = localStorage.getItem("access_token");
  if (token) {
    redirect(307, "/documents");
  }
}
