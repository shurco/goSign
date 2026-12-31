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
