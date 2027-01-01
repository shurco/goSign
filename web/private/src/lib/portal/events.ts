// The only place where the page tells the outside what happens. No event carries a value of a field:
// a page of another site may listen.

export type PortalEvent =
  | { type: "ready" }
  | { type: "resize"; height: number }
  | { type: "signed" }
  | { type: "completed" }
  | { type: "declined" }
  | { type: "expired" }
  | { type: "error"; code: string };

/** The value if it is exactly an origin, otherwise "". It keeps "*" and "/" out of postMessage. */
function originOf(value: string): string {
  try {
    return new URL(value).origin === value ? value : "";
  } catch {
    return "";
  }
}

/**
 * Tells the page around this one what happens. The SDK (static/embed.js) puts the origin of that page
 * into the fragment of the address, where no server or log sees it. A message goes to that origin
 * only, and the browser drops it if another page is around. Without an origin nothing is sent.
 *
 * Call it before the first step of the portal: a new entry of the history drops the fragment.
 */
export function parentTeller(view: Window = window): (event: PortalEvent) => void {
  const origin = originOf(new URLSearchParams(view.location.hash.slice(1)).get("origin") ?? "");
  return (event) => {
    if (origin && view.parent !== view) {
      view.parent.postMessage({ source: "gosign", ...event }, origin);
    }
  };
}
