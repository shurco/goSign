// The bar at the bottom of the screen: a message, and a change that can still be taken back.
// ToastBar.svelte shows it and is mounted once, so a countdown goes on across screens.

import { errorText } from "@/services/api-errors";

const UNDO_MS = 8000;
const MESSAGE_MS = 3500;

export interface Deferred {
  /** What has been done, e.g. "Deleted" */
  message: string;
  /** Changes the screen at once */
  apply: () => void;
  /** Puts the screen back: on undo, and if the server refuses. Only this change, not a snapshot. */
  revert: () => void;
  /** Sends the change. Pass `init` to the request: it lets the request outlive the page. */
  commit: (init: RequestInit) => Promise<unknown>;
  /** Sent as soon as the tab is hidden: such a change must not wait for the user to come back */
  sendOnHide?: boolean;
}

interface Notice {
  message: string;
  error: boolean;
  /** Where to see what the message is about */
  link?: { label: string; href: string };
}

class Bar {
  notice = $state.raw<Notice | null>(null);
  undo = $state.raw<Deferred | null>(null);
  /** Of what is shown, in px: other bars at the bottom of the screen stand above it */
  height = $state(0);
}

export const bar = new Bar();

/** Why the countdowns stand still */
type Hold = "pointer" | "focus" | "hidden";
const held: Record<Hold, boolean> = { pointer: false, focus: false, hidden: false };

function countdown(ms: number, done: () => void) {
  let left = ms;
  let since = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const stop = () => {
    if (timer !== undefined) {
      clearTimeout(timer);
      timer = undefined;
      left -= Date.now() - since;
    }
  };
  const sync = () => {
    if (Object.values(held).some(Boolean)) {
      stop();
    } else if (timer === undefined) {
      since = Date.now();
      timer = setTimeout(done, left);
    }
  };
  sync();
  return { stop, sync };
}

let noticeClock: ReturnType<typeof countdown> | undefined;
let undoClock: ReturnType<typeof countdown> | undefined;

export function hold(reason: Hold, on: boolean): void {
  held[reason] = on;
  if (held.hidden && bar.undo?.sendOnHide) {
    void flush();
  }
  noticeClock?.sync();
  undoClock?.sync();
}

/** A removed button sends no `blur` or `pointerleave`, so its hold would never end. */
function release(): void {
  hold("pointer", false);
  hold("focus", false);
}

function show(notice: Notice, ms?: number): void {
  noticeClock?.stop();
  bar.notice = notice;
  noticeClock = ms ? countdown(ms, dismiss) : undefined;
}

/** Tells what has happened. With `keep` the message stays until the user closes it. */
export function toast(message: string, { keep = false, link }: { keep?: boolean; link?: Notice["link"] } = {}): void {
  // A link needs more time than words
  show({ message, error: false, link }, keep ? undefined : link ? UNDO_MS : MESSAGE_MS);
}

/** Tells why something has failed. The message stays until the user closes it. */
export function toastError(error: unknown): void {
  show({ message: errorText(error), error: true });
}

export function dismiss(): void {
  noticeClock?.stop();
  noticeClock = undefined;
  bar.notice = null;
  release();
}

/** Ends the countdown of the waiting change and hands it over. */
function take(): Deferred | null {
  const action = bar.undo;
  if (action) {
    undoClock?.stop();
    undoClock = undefined;
    bar.undo = null;
    release();
  }
  return action;
}

/** Changes the screen at once and the server 8 seconds later, unless the user takes it back. */
export function deferred(action: Deferred): void {
  void flush(); // only one change waits at a time
  action.apply();
  bar.undo = action;
  undoClock = countdown(UNDO_MS, () => void flush());
}

export function undo(): void {
  take()?.revert();
}

/** Sends the waiting change now. */
export async function flush(): Promise<void> {
  const action = take();
  if (!action) {
    return;
  }
  try {
    await action.commit({ keepalive: true });
  } catch (error) {
    console.error("Failed to send a change:", error);
    action.revert();
    toastError(error);
  }
}
