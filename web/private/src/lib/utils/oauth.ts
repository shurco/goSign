/**
 * The page that starts a sign-in with Google or GitHub sets this in sessionStorage, to any value,
 * right before it leaves for the provider. Nothing starts one yet.
 */
export const OAUTH_STARTED = "oauth_started";

/**
 * Tells once whether this tab has started a sign-in. Without this check a link of a stranger could
 * sign the person into the account of the stranger.
 */
export function takeOAuthStart(): boolean {
  const started = sessionStorage.getItem(OAUTH_STARTED) !== null;
  sessionStorage.removeItem(OAUTH_STARTED);
  return started;
}
