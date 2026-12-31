import { redirect } from "@sveltejs/kit";
import type { Profile } from "@/models";
import { apiGet } from "@/services/api";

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

let cachedAdmin: { isAdmin: boolean | null; checkedAt: number } = { isAdmin: null, checkedAt: 0 };
const ADMIN_CACHE_TTL = 5 * 60 * 1000;

if (typeof window !== "undefined") {
  window.addEventListener("gosign:clear-admin-cache", () => {
    cachedAdmin = { isAdmin: null, checkedAt: 0 };
  });
}

/** Guard for administrators of the server with a 5-minute cache, invalidated by "gosign:clear-admin-cache". */
export async function requireAdmin(fullPath: string): Promise<void> {
  const now = Date.now();
  if (cachedAdmin.isAdmin === null || now - cachedAdmin.checkedAt > ADMIN_CACHE_TTL) {
    try {
      const response = await apiGet<Profile>("/users/me");
      cachedAdmin = { isAdmin: response.data.server_admin, checkedAt: now };
    } catch (error) {
      console.error("Failed to check admin access:", error);
      cachedAdmin = { isAdmin: null, checkedAt: 0 };
      redirect(307, `/auth/signin?redirect=${encodeURIComponent(fullPath)}`);
    }
  }
  if (!cachedAdmin.isAdmin) {
    redirect(307, "/documents");
  }
}

/** Redirect authenticated users away from signin/signup pages. */
export function redirectIfAuthenticated(): void {
  const token = localStorage.getItem("access_token");
  if (token) {
    redirect(307, "/documents");
  }
}
