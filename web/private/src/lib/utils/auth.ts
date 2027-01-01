import { clearDrafts } from "@/editor/drafts";
import { t } from "@/i18n/index.svelte";
import { apiUrl, requiresAuth } from "@/services/api-base";
import { toast } from "@/ui/toast.svelte";

/**
 * The access token lives in memory only, and the refresh token in a cookie that scripts cannot read.
 * The storage keeps who is signed in, as "<user> <organization>". It is no secret: it tells a new tab
 * that there is a session to renew, and its changes tell the other tabs about a sign-out, another
 * user or another organization.
 */
const SESSION_KEY = "firmisto_session";
let accessToken: string | null = null;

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
 * Forget the session and redirect to login
 */
function clearSessionAndRedirect(returnTo?: string): void {
  tabIdentity = null;
  accessToken = null;
  localStorage.removeItem(SESSION_KEY);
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

/** Tell who sends requests with the token and in which organization. Null if it cannot be read. */
function identityOf(token: string | null): string | null {
  const { sub, org } = claimsOf(token);
  return sub ? `${sub} ${org}` : null;
}

/** Tell if somebody is signed in here. The session may have ended meanwhile: the server knows. */
export function signedIn(): boolean {
  return localStorage.getItem(SESSION_KEY) !== null;
}

/** Take the access token of a session that the server has just opened or renewed. */
export function startSession(token: string): void {
  accessToken = token;
  localStorage.setItem(SESSION_KEY, identityOf(token) ?? "");
}

/** The ids of the user and the organization of this session, "" without one. */
export function sessionIds(): { user: string; organization: string } {
  const [user = "", organization = ""] = (localStorage.getItem(SESSION_KEY) ?? "").split(" ");
  return { user, organization };
}

/**
 * Tell if another tab has signed this user out, signed another one in or switched the
 * organization. Then this tab must be reloaded: it shows the old data and would send requests
 * with the new session.
 * A tab that has sent nothing as a user, like the page of a signer, is never affected.
 */
export function sessionChanged(event: StorageEvent): boolean {
  return tabIdentity !== null && event.key === SESSION_KEY && event.newValue !== tabIdentity;
}

/**
 * Notify listeners (admin guard, current user) that what they know about the user is outdated
 */
export function clearAdminCache(): void {
  window.dispatchEvent(new CustomEvent("firmisto:clear-admin-cache"));
}

export async function logout(): Promise<void> {
  if (beforeLeaveFn) {
    await beforeLeaveFn();
  }
  // Awaited: the answer takes the cookie away, and a sign-in that starts before it arrives would
  // lose its own cookie.
  const response = await fetch(apiUrl("/auth/signout"), { method: "POST" }).catch(() => null);
  if (!response?.ok) {
    // The cookie and the session on the server still work: to show the person as gone would be false.
    toast(t("auth.signOutFailed"), { keep: true });
    return;
  }
  clearDrafts();
  clearSessionAndRedirect();
}

/**
 * Renew the session of the cookie
 * @returns the new access token, null if there is none to use
 */
async function renewSession(): Promise<string | null> {
  const before = localStorage.getItem(SESSION_KEY);
  try {
    const response = await fetch(apiUrl("/auth/refresh"), { method: "POST" });

    if (!response.ok) {
      // Only 401 and 403 say that the session is over. After any other failure it may still work.
      // Somebody may have signed in or out here meanwhile: that is not for this answer to undo.
      if ((response.status === 401 || response.status === 403) && localStorage.getItem(SESSION_KEY) === before) {
        // The session has ended by itself, so bring the person back to where they were
        clearSessionAndRedirect(window.location.pathname + window.location.search);
      }
      return null;
    }

    const { data } = await response.json();
    if (!data?.access_token) {
      console.error("No access token in the answer to a refresh");
      return null;
    }
    // Signed out, or another one signed in, while the server was answering.
    const now = localStorage.getItem(SESSION_KEY);
    if (now !== before && now !== identityOf(data.access_token)) {
      return null;
    }
    startSession(data.access_token);
    return data.access_token;
  } catch (error) {
    // A network error says nothing about the session
    console.error("Error refreshing token:", error);
    return null;
  }
}

/**
 * Runs the renewal while no other tab of the browser renews: each one then sends the cookie that the one
 * before has set, and none is two renewals behind, which would close the session. Without Web Locks,
 * on plain http, the tabs are on their own.
 */
const oneTabAtATime = (renew: () => Promise<string | null>): Promise<string | null> =>
  navigator.locks ? navigator.locks.request("firmisto_refresh", renew) : renew();

/** Renew the session once for all requests that wait for it. */
export function refreshSession(): Promise<string | null> {
  refreshPromise ??= oneTabAtATime(renewSession).finally(() => (refreshPromise = null));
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

  // Signed out here or in another tab: the token in memory has gone with the session. The refresh
  // redirects to login itself if the session has ended. After any other failure it stays, so the
  // user can retry.
  const token = signedIn() ? (accessToken ?? (await refreshSession())) : null;
  if (!token) {
    return createUnauthorizedResponse();
  }

  // Another user has signed in in this browser, or this one has switched the organization, and
  // the storage event has not arrived yet.
  const identity = identityOf(token);
  if (localStorage.getItem(SESSION_KEY) !== (identity ?? "") || (tabIdentity !== null && tabIdentity !== identity)) {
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

  // Repeat the request only as the user who has sent it, in the same organization: the cookie may
  // be the one of another user by now. Who has been removed from the organization gets a token for
  // the personal one.
  const newToken = await refreshSession();
  if (!newToken) {
    return createUnauthorizedResponse();
  }
  if (identityOf(newToken) !== identity) {
    window.location.reload();
    return createUnauthorizedResponse();
  }
  return send(newToken);
}

/** The server has done what it was asked for unless the outcome is "refused". */
type OrganizationAnswer = { outcome: "stored" | "lost"; data: any } | { outcome: "refused"; code?: string };

/**
 * Send a request that moves the session to another organization of the user, and take its token.
 * "lost": there is no token in the answer, or the user has signed out or somebody else has signed in.
 */
async function requestOrganization(path: string, body: object = {}): Promise<OrganizationAnswer> {
  const response = await fetchWithAuth(apiUrl(path), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body)
  });
  if (!response.ok) {
    const { code } = await response.json().catch(() => ({}));
    return { outcome: "refused", code };
  }

  const { data } = await response.json();
  if (!data.access_token || claimsOf(data.access_token).sub !== sessionIds().user) {
    return { outcome: "lost", data };
  }
  startSession(data.access_token);
  return { outcome: "stored", data };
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
  const { outcome } = await requestOrganization(`/organizations/${organizationId}/switch`);
  if (outcome !== "stored") {
    return false;
  }
  window.location.reload();
  return true;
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
  const answer = await requestOrganization("/invitations/accept", { token });
  if (answer.outcome === "refused") {
    return { joined: false, code: answer.code };
  }
  return { joined: true, opened: answer.outcome === "stored", alreadyMember: answer.data.already_member };
}
