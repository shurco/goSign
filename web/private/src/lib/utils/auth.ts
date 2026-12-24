import { apiUrl, requiresAuth } from "@/services/api-base";

let isRefreshing = false;
let refreshPromise: Promise<string | null> | null = null;
let navigateFn: ((path: string) => void | Promise<void>) | null = null;

/**
 * Register a client-side navigation function (SvelteKit `goto`) so auth
 * redirects don't trigger a full page reload.
 */
export function setAuthNavigate(navigate: (path: string) => void | Promise<void>): void {
  navigateFn = navigate;
}

/**
 * Check if current path is an auth page
 */
function isAuthPage(): boolean {
  const path = window.location.pathname;
  return path.startsWith("/auth/") || path === "/signin" || path === "/signup";
}

/**
 * Redirect to login page (unified function)
 */
function redirectToLogin(): void {
  if (isAuthPage()) {
    return;
  }

  if (navigateFn) {
    try {
      void navigateFn("/auth/signin");
      return;
    } catch {
      // Fall through to window.location
    }
  }

  window.location.href = "/auth/signin";
}

/**
 * Clear tokens and redirect to login
 */
function clearTokensAndRedirect(): void {
  localStorage.removeItem("access_token");
  localStorage.removeItem("refresh_token");
  redirectToLogin();
}

/**
 * Notify listeners (admin guard) that the cached role must be re-fetched
 */
export function clearAdminCache(): void {
  window.dispatchEvent(new CustomEvent("gosign:clear-admin-cache"));
}

export async function logout(): Promise<void> {
  const refreshToken = localStorage.getItem("refresh_token");

  localStorage.removeItem("access_token");
  localStorage.removeItem("refresh_token");
  localStorage.removeItem("user_role");
  clearAdminCache();

  // Try to invalidate refresh token on server (optional, don't wait for response)
  if (refreshToken) {
    fetch(apiUrl("/auth/signout"), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ refresh_token: refreshToken })
    }).catch(() => {});
  }

  redirectToLogin();
}

const OTHER_TAB_WAIT_MS = 1000;
const OTHER_TAB_POLL_MS = 50;

/**
 * Get the access token of a pair that another tab has stored in place of the refused refresh token.
 * Tabs share one refresh token and it works once, so the refusal can arrive before the other tab
 * has stored its new pair.
 * @returns null if no new pair appears in time or the tokens are removed
 */
async function accessTokenFromOtherTab(refusedToken: string): Promise<string | null> {
  const deadline = Date.now() + OTHER_TAB_WAIT_MS;
  for (;;) {
    const storedToken = localStorage.getItem("refresh_token");
    if (storedToken !== refusedToken) {
      return storedToken ? localStorage.getItem("access_token") : null;
    }
    // A background tab may wake up late, so the storage is checked once more after the deadline.
    if (Date.now() >= deadline) {
      return null;
    }
    await new Promise((resolve) => setTimeout(resolve, OTHER_TAB_POLL_MS));
  }
}

/**
 * Refresh access token using refresh token
 * @returns New access token or null if refresh failed
 */
async function refreshAccessToken(): Promise<string | null> {
  if (isRefreshing && refreshPromise) {
    return refreshPromise;
  }

  isRefreshing = true;
  refreshPromise = (async () => {
    try {
      const refreshToken = localStorage.getItem("refresh_token");
      if (!refreshToken) {
        return null;
      }

      const response = await fetch(apiUrl("/auth/refresh"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "include",
        body: JSON.stringify({ refresh_token: refreshToken })
      });

      if (!response.ok) {
        // Only redirect on auth errors (401/403) - token is invalid
        // For other errors (network, server errors), don't redirect - might be temporary
        if (response.status === 401 || response.status === 403) {
          const newToken = await accessTokenFromOtherTab(refreshToken);
          if (newToken) {
            return newToken;
          }
          // Token is invalid, clear and redirect
          clearTokensAndRedirect();
        }
        return null;
      }

      const data = await response.json();

      // Handle different response formats
      let newAccessToken: string | undefined;
      let newRefreshToken: string | undefined;

      if (data.data) {
        // Format: { success: true, message: "...", data: { access_token: "...", refresh_token: "..." } }
        newAccessToken = data.data.access_token;
        newRefreshToken = data.data.refresh_token;
      } else if (data.access_token) {
        // Format: { access_token: "...", refresh_token: "..." }
        newAccessToken = data.access_token;
        newRefreshToken = data.refresh_token;
      }

      if (!newAccessToken) {
        console.error("Failed to get access token from refresh response:", data);
        // Don't redirect here - might be temporary issue with response format
        // Only redirect if we get 401/403 from the refresh endpoint itself
        return null;
      }

      localStorage.setItem("access_token", newAccessToken);
      if (newRefreshToken) {
        localStorage.setItem("refresh_token", newRefreshToken);
      }

      return newAccessToken;
    } catch (error) {
      // Only redirect on auth errors, not on network errors
      console.error("Error refreshing token:", error);
      // Don't redirect immediately - let the calling code handle it
      return null;
    } finally {
      isRefreshing = false;
      refreshPromise = null;
    }
  })();

  return refreshPromise;
}

/**
 * Get Authorization header with current token
 */
export function getAuthHeaders(): Record<string, string> {
  const token = localStorage.getItem("access_token");
  if (!token || token.trim() === "") {
    return {};
  }
  return {
    Authorization: `Bearer ${token.trim()}`
  };
}

/**
 * Merge headers from options into new Headers object
 */
function mergeHeaders(options: RequestInit): Headers {
  const headers = new Headers();

  if (options.headers) {
    if (options.headers instanceof Headers) {
      options.headers.forEach((value, key) => {
        headers.set(key, value);
      });
    } else if (Array.isArray(options.headers)) {
      options.headers.forEach(([key, value]) => {
        headers.set(key, value);
      });
    } else {
      Object.entries(options.headers).forEach(([key, value]) => {
        if (typeof value === "string") {
          headers.set(key, value);
        }
      });
    }
  }

  return headers;
}

/**
 * Create unauthorized response
 */
function createUnauthorizedResponse(): Response {
  return new Response(JSON.stringify({ error: "Unauthorized" }), {
    status: 401,
    statusText: "Unauthorized",
    headers: { "Content-Type": "application/json" }
  });
}

/**
 * Fetch with automatic token refresh on 401
 */
export async function fetchWithAuth(url: string, options: RequestInit = {}): Promise<Response> {
  // Protected API paths need a Bearer token; public API paths
  // (auth, public signing, verify, invitations) pass through.
  const needsAuth = requiresAuth(url);

  if (needsAuth && isAuthPage()) {
    return createUnauthorizedResponse();
  }

  // Get or refresh token if auth is required
  if (needsAuth) {
    let token = localStorage.getItem("access_token");

    if (!token) {
      // Try to refresh token
      const newToken = await refreshAccessToken();
      if (!newToken) {
        // Check if refresh token still exists
        const refreshToken = localStorage.getItem("refresh_token");
        if (!refreshToken) {
          // Refresh token was cleared (likely by refreshAccessToken on 401/403)
          // User is already being redirected, just return error
          return createUnauthorizedResponse();
        }
        // Refresh failed but token still exists - might be temporary error
        // Don't redirect, just return error and let user retry
        return createUnauthorizedResponse();
      }
      token = localStorage.getItem("access_token");
    }

    if (!token || token.trim() === "") {
      return createUnauthorizedResponse();
    }

    const headers = mergeHeaders(options);
    headers.set("Authorization", `Bearer ${token.trim()}`);
    options.headers = headers;
  }

  const response = await fetch(url, options);

  // Handle 401 with token refresh
  if (response.status === 401 && needsAuth) {
    // Don't refresh if already on auth page
    if (isAuthPage()) {
      return createUnauthorizedResponse();
    }

    if (isRefreshing && refreshPromise) {
      await refreshPromise;
      const refreshedToken = localStorage.getItem("access_token");
      if (!refreshedToken || refreshedToken.trim() === "") {
        // Check if refresh token still exists - if not, user was logged out
        const refreshToken = localStorage.getItem("refresh_token");
        if (!refreshToken) {
          // Refresh token was cleared (likely by refreshAccessToken on 401/403)
          // User is already being redirected, just return error
          return createUnauthorizedResponse();
        }
        // Refresh failed but token still exists - might be temporary error
        // Don't redirect, just return error and let user retry
        return createUnauthorizedResponse();
      }
      const newHeaders = mergeHeaders(options);
      newHeaders.set("Authorization", `Bearer ${refreshedToken.trim()}`);
      return fetch(url, { ...options, headers: newHeaders });
    }

    const newToken = await refreshAccessToken();
    if (!newToken) {
      // Check if refresh token still exists - if not, user was logged out
      const refreshToken = localStorage.getItem("refresh_token");
      if (!refreshToken) {
        // Refresh token was cleared (likely by refreshAccessToken on 401/403)
        // User is already being redirected, just return error
        return createUnauthorizedResponse();
      }
      // Refresh failed but token still exists - might be temporary error
      // Don't redirect, just return error and let user retry
      return createUnauthorizedResponse();
    }

    // Retry the original request with new token
    const newHeaders = mergeHeaders(options);
    newHeaders.set("Authorization", `Bearer ${newToken.trim()}`);
    return fetch(url, { ...options, headers: newHeaders });
  }

  return response;
}
