/**
 * Takes the secrets of a link from an email, or of the return from the sign-in provider, out of the
 * address. They are after the "#", which a browser never sends to a server. The entry in the history
 * is replaced too, so nobody finds them there later.
 */
export function takeFragment(): URLSearchParams {
  const values = new URLSearchParams(window.location.hash.slice(1));
  if (window.location.hash) {
    // The state belongs to the router of SvelteKit. Its own replaceState does not work before the first page is shown.
    window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search);
  }
  return values;
}
