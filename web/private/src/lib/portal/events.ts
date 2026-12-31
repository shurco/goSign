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

export function createEvents(onevent: (event: PortalEvent) => void = () => {}) {
  return {
    ready: () => onevent({ type: "ready" }),
    resize: (height: number) => onevent({ type: "resize", height }),
    signed: () => onevent({ type: "signed" }),
    completed: () => onevent({ type: "completed" }),
    declined: () => onevent({ type: "declined" }),
    expired: () => onevent({ type: "expired" }),
    error: (code: string) => onevent({ type: "error", code })
  };
}

export type PortalEvents = ReturnType<typeof createEvents>;
