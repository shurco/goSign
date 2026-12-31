import { clearDrafts } from "@/editor/drafts";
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

let beforeLeaveFn: (() => Promise<void>) | null = null;

/** Register what has to reach the server while the tab still has its session and organization. */
export function setBeforeLeave(send: () => Promise<void>): void {
  beforeLeaveFn = send;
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
 * @param returnTo the page to come back to after signing in
 */
function redirectToLogin(returnTo?: string): void {
  // A page for anybody stays when its session ends by itself
  if (isAuthPage() || /^\/verify(\?|$)/.test(returnTo ?? "")) {
    return;
  }

  const signin = returnTo ? `/auth/signin?redirect=${encodeURIComponent(returnTo)}` : "/auth/signin";
  if (navigateFn) {
    try {
      void navigateFn(signin);
      return;
    } catch {
      // Fall through to window.location
    }
  }

  window.location.href = signin;
}

/**
 * The user and organization this tab has sent requests for, so whose data it shows.
 * Null after a sign-out here.
 */
let tabIdentity: string | null = null;

/**
 * Clear tokens and redirect to login
 */
function clearTokensAndRedirect(returnTo?: string): void {
  tabIdentity = null;
  localStorage.removeItem("access_token");
  localStorage.removeItem("refresh_token");
  clearAdminCache();
  redirectToLogin(returnTo);
}

/**
 * Read the claims of a token. The signature is not checked, that is up to the server.
 * @returns an empty object if there is no token or it cannot be read
 */
function claimsOf(token: string | null): { sub?: string; org?: string } {
  try {
    const payload = (token ?? "").split(".")[1].replace(/-/g, "+").replace(/_/g, "/");
    return JSON.parse(atob(payload));
  } catch {
    return {};
  }
}

function isSameUser(token: string | null, otherToken: string | null): boolean {
  return claimsOf(token).sub === claimsOf(otherToken).sub;
}

/** Tell who sends requests with the token and in which organization. Null if it cannot be read. */
function identityOf(token: string | null): string | null {
  const { sub, org } = claimsOf(token);
  return sub ? `${sub} ${org}` : null;
}

/** The ids of the user and the organization of this session, "" without one. */
export function sessionIds(): { user: string; organization: string } {
  const { sub = "", org = "" } = claimsOf(localStorage.getItem("access_token"));
  return { user: sub, organization: org };
}

/**
 * Tell if another tab has signed this user out, signed another one in or switched the
 * organization. Then this tab must be reloaded: it shows the old data and would send requests
 * with the new token.
 * A tab that has sent nothing as a user, like the page of a signer, is never affected.
 */
export function sessionChanged(event: StorageEvent): boolean {
  return tabIdentity !== null && event.key === "access_token" && identityOf(event.newValue) !== tabIdentity;
}

/**
 * Get the access token of the pair in the storage if it belongs to the user of the refresh token.
 */
function storedAccessToken(refreshToken: string): string | null {
  const accessToken = localStorage.getItem("refresh_token") ? localStorage.getItem("access_token") : null;
  return accessToken && isSameUser(accessToken, refreshToken) ? accessToken : null;
}

/**
 * Invalidate a refresh token on the server (optional, doesn't wait for the response)
 */
function revokeRefreshToken(refreshToken: string): void {
  fetch(apiUrl("/auth/signout"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh_token: refreshToken })
  }).catch(() => {});
}

/**
 * Store the new pair that the server has given in place of the old refresh token.
 * @returns false if the user has signed out or got another pair while the server was answering.
 * Storing this one would bring the old session back, so it is revoked.
 */
function replacePair(oldRefreshToken: string, accessToken: string, refreshToken?: string): boolean {
  if (localStorage.getItem("refresh_token") !== oldRefreshToken) {
    if (refreshToken) {
      revokeRefreshToken(refreshToken);
    }
    return false;
  }

  localStorage.setItem("access_token", accessToken);
  if (refreshToken) {
    localStorage.setItem("refresh_token", refreshToken);
  }
  return true;
}

/**
 * Keep the pair that comes with a new password of the own account: the server has ended every
 * other session, also the one of the stored pair. If the user has signed out or another one has
 * signed in while the server was answering, the pair is revoked instead.
 */
export function keepOwnPair(accessToken: string, refreshToken: string): void {
  const stored = localStorage.getItem("refresh_token");
  if (stored && isSameUser(stored, accessToken)) {
    localStorage.setItem("access_token", accessToken);
    localStorage.setItem("refresh_token", refreshToken);
  } else {
    revokeRefreshToken(refreshToken);
  }
}

/**
 * Notify listeners (admin guard, current user) that what they know about the user is outdated
 */
export function clearAdminCache(): void {
  window.dispatchEvent(new CustomEvent("gosign:clear-admin-cache"));
}

export async function logout(): Promise<void> {
  if (beforeLeaveFn) {
    await beforeLeaveFn();
  }
  const refreshToken = localStorage.getItem("refresh_token");
  if (refreshToken) {
    revokeRefreshToken(refreshToken);
  }
  clearDrafts();
  clearTokensAndRedirect();
}

const OTHER_TAB_WAIT_MS = 1000;
const OTHER_TAB_POLL_MS = 50;

/**
 * Get the access token of a pair that another tab has stored in place of the refused refresh token.
 * Tabs share one refresh token and it works once, so the refusal can arrive before the other tab
 * has stored its new pair.
 * @returns null if no new pair of the same user appears in time
 */
async function accessTokenFromOtherTab(refusedToken: string): Promise<string | null> {
  const deadline = Date.now() + OTHER_TAB_WAIT_MS;
  for (;;) {
    if (localStorage.getItem("refresh_token") !== refusedToken) {
      return storedAccessToken(refusedToken);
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
          // Token is invalid, clear and redirect, unless another user has signed in meanwhile
          const storedToken = localStorage.getItem("refresh_token");
          if (!storedToken || storedToken === refreshToken) {
            // The session has ended by itself, so bring the person back to where they were
            clearTokensAndRedirect(window.location.pathname + window.location.search);
          }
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

      return replacePair(refreshToken, newAccessToken, newRefreshToken)
        ? newAccessToken
        : storedAccessToken(refreshToken);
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
  if (!requiresAuth(url)) {
    return fetch(url, options);
  }

  if (isAuthPage()) {
    return createUnauthorizedResponse();
  }

  // The refresh redirects to login itself if the session has ended. After any other failure the
  // tokens stay, so the user can retry.
  const token = localStorage.getItem("access_token") || (await refreshAccessToken());
  if (!token) {
    return createUnauthorizedResponse();
  }

  // Another user has signed in in this browser, or this one has switched the organization, and
  // the storage event has not arrived yet.
  const identity = identityOf(token);
  if (tabIdentity !== null && tabIdentity !== identity) {
    window.location.reload();
    return createUnauthorizedResponse();
  }
  tabIdentity = identity;

  const send = (accessToken: string) => {
    const headers = mergeHeaders(options);
    headers.set("Authorization", `Bearer ${accessToken.trim()}`);
    return fetch(url, { ...options, headers });
  };

  const response = await send(token);
  if (response.status !== 401) {
    return response;
  }

  // Don't refresh if already on auth page
  if (isAuthPage()) {
    return createUnauthorizedResponse();
  }

  // Repeat the request only as the user who has sent it, in the same organization: the storage may
  // hold tokens of another user by now, so nothing here reads it again. Who has been removed from
  // the organization gets a token for the personal one.
  const newToken = await refreshAccessToken();
  if (!newToken) {
    return createUnauthorizedResponse();
  }
  if (identityOf(newToken) !== identity) {
    window.location.reload();
    return createUnauthorizedResponse();
  }
  return send(newToken);
}

/**
 * The server has done what it was asked for unless the outcome is "refused". But the pair may be
 * "replaced": the same user has got another one meanwhile; or "lost": there is none in the answer,
 * the user has signed out or somebody else has signed in.
 */
type PairAnswer = { outcome: "stored" | "replaced" | "lost"; data: any } | { outcome: "refused"; code?: string };

/**
 * Send a request that answers with a pair for another organization of the user, and store the pair.
 */
async function requestPair(path: string, body: object = {}): Promise<PairAnswer> {
  const refreshToken = localStorage.getItem("refresh_token") ?? "";
  const response = await fetchWithAuth(apiUrl(path), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ...body, refresh_token: refreshToken })
  });
  if (!response.ok) {
    const { code } = await response.json().catch(() => ({}));
    return { outcome: "refused", code };
  }

  const { data } = await response.json();
  if (!data.access_token) {
    return { outcome: "lost", data };
  }
  if (replacePair(refreshToken, data.access_token, data.refresh_token)) {
    return { outcome: "stored", data };
  }
  return { outcome: isSameUser(localStorage.getItem("refresh_token"), refreshToken) ? "replaced" : "lost", data };
}

/**
 * Get a pair for another organization of the user. The page still shows the data of the old one.
 */
async function openOrganization(organizationId: string): Promise<boolean> {
  // The pair may be replaced while the server answers: by another tab, or by the refresh of this
  // very request if the access token has expired. The second try is with the new pair.
  for (let attempt = 0; attempt < 2; attempt++) {
    const { outcome } = await requestPair(`/organizations/${organizationId}/switch`);
    if (outcome !== "replaced") {
      return outcome === "stored";
    }
  }
  return false;
}

/**
 * Work in another organization of the user and reload the page, because all its data is of the
 * old one.
 * @returns false if the organization has not been switched
 */
export async function switchOrganization(organizationId: string): Promise<boolean> {
  if (beforeLeaveFn) {
    await beforeLeaveFn();
  }
  const opened = await openOrganization(organizationId);
  if (opened) {
    window.location.reload();
  }
  return opened;
}

/**
 * Enter the organization of the invitation. The caller must load the next page anew: this one
 * still belongs to the old organization.
 * @returns the code of the error if the server has refused. If the organization is not opened, the
 * user is a member of it, but has to sign in again.
 */
export async function acceptInvitation(
  token: string
): Promise<{ joined: true; opened: boolean; alreadyMember: boolean } | { joined: false; code?: string }> {
  const answer = await requestPair("/invitations/accept", { token });
  if (answer.outcome === "refused") {
    return { joined: false, code: answer.code };
  }
  // The invitation is used up, so the second try is an ordinary switch, and a failure of it is
  // not a failure to accept.
  const opened =
    answer.outcome === "stored" ||
    (answer.outcome === "replaced" && (await openOrganization(answer.data.organization_id).catch(() => false)));
  return { joined: true, opened, alreadyMember: answer.data.already_member };
}
