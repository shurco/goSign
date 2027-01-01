/**
 * The storage of the browser, null on the page for a frame of another site: there the browser cuts it
 * off from the rest or closes it. A closed storage throws, as everywhere.
 */
export function pageStorage(): Storage | null {
  return globalThis.location?.pathname.startsWith("/embed/") ? null : localStorage;
}
