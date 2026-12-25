/**
 * The invitation that somebody has opened without being signed in. It is in the storage of the
 * browser, not in the address of the page, because the way back to it may go through a link from
 * an email, which opens a new tab.
 */
interface OpenInvitation {
  token: string;
  email: string;
}

const KEY = "invitation";

export function rememberInvitation(invitation: OpenInvitation): void {
  localStorage.setItem(KEY, JSON.stringify(invitation));
}

export function forgetInvitation(): void {
  localStorage.removeItem(KEY);
}

/** Where a person goes after signing in: back to the open invitation if there is one. */
export function pageAfterSignIn(): string {
  return openInvitation() ? "/invite" : "/dashboard";
}

export function openInvitation(): OpenInvitation | null {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? "null");
  } catch {
    return null;
  }
}
