// Saving by itself: one write at a time, after a second of quiet and at least every ten seconds.
import { ApiError } from "@/services/api";
import type { Form } from "./form";

export const QUIET_MS = 1000;
export const LONGEST_MS = 10_000;
export const RETRY_MS = [2000, 5000, 15_000, 30_000];

/** `waiting`: the server is busy. `invalid`: it refuses this form, the next change is tried again. */
export type SaveState =
  "saved" | "pending" | "offline" | "waiting" | "denied" | "expired" | "conflict" | "invalid" | "failed";

export interface Saving<T = Form> {
  /** The form as it is now */
  form: () => T;
  revision: number;
  /** Resolves with the new revision */
  write: (form: T, revision: number) => Promise<number>;
  keep: (form: T, revision: number) => void;
  drop: () => void;
}

function stateOf(error: unknown): SaveState {
  if (!(error instanceof ApiError)) {
    return error instanceof TypeError ? "offline" : "failed";
  }
  if (error.status === 429 || error.status >= 500) {
    return "waiting";
  }
  const states: Record<number, SaveState> = {
    400: "invalid",
    401: "expired",
    403: "denied",
    409: "conflict",
    413: "invalid",
    422: "invalid"
  };
  return states[error.status] ?? "failed";
}

/** The editor saves its form with this, the send page its draft. */
export function createAutosave<T = Form>({ form, revision, write, keep, drop }: Saving<T>) {
  let state = $state<SaveState>("saved");
  /** Time of the last write, in ms */
  let savedAt = $state(0);
  let refused = $state.raw<string[]>([]);
  /** A write is on its way */
  let writing = $state(false);
  let saved = form();
  let flight: Promise<boolean> | null = null;
  let quiet: ReturnType<typeof setTimeout> | undefined;
  let longest: ReturnType<typeof setTimeout> | undefined;
  let attempts = 0;
  /** The screen is gone: what is on its way may still arrive, nothing new is planned */
  let closed = false;
  /** Answers to writes of before a reset are not about this form */
  let generation = 0;

  const retrying = () => state === "offline" || state === "waiting";

  function stop(): void {
    clearTimeout(quiet);
    clearTimeout(longest);
    longest = undefined;
  }

  function schedule(): void {
    clearTimeout(quiet);
    quiet = setTimeout(send, QUIET_MS);
    longest ??= setTimeout(send, LONGEST_MS);
  }

  function succeeded(sent: T, next: number): void {
    revision = next;
    saved = sent;
    savedAt = Date.now();
    attempts = 0;
    refused = [];
    if (form() === sent) {
      state = "saved";
      drop();
    } else {
      state = "pending";
      keep(form(), revision);
      // A hidden tab may be closed before the quiet is over
      if (document.visibilityState === "hidden") {
        void send();
      } else {
        schedule();
      }
    }
  }

  function failed(error: unknown): void {
    state = stateOf(error);
    refused = error instanceof ApiError ? Object.keys(error.data?.fields ?? {}).filter(Boolean) : [];
    if (retrying() && !closed) {
      stop();
      quiet = setTimeout(send, RETRY_MS[Math.min(attempts++, RETRY_MS.length - 1)]);
    }
  }

  /** Writes what is not written yet. True if the write has been taken. */
  function send(): Promise<boolean> {
    if (flight) {
      return flight;
    }
    stop();
    const sent = form();
    if (sent === saved || state === "conflict") {
      return Promise.resolve(sent === saved);
    }
    const run = generation;
    writing = true;
    flight = write(sent, revision)
      .then((next) => {
        flight = null;
        writing = false;
        if (run === generation) {
          succeeded(sent, next);
        }
        return true;
      })
      .catch((error) => {
        flight = null;
        writing = false;
        if (run === generation) {
          console.error("Failed to save:", error);
          failed(error);
        }
        return false;
      });
    return flight;
  }

  return {
    get state() {
      return state;
    },
    get writing() {
      return writing;
    },
    get savedAt() {
      return savedAt;
    },
    /** Ids of the fields that the server has refused */
    get refused() {
      return refused;
    },
    get dirty() {
      return form() !== saved;
    },
    get revision() {
      return revision;
    },
    /** Call after every change of the form. */
    change(): void {
      const current = form();
      if (current === saved && !flight) {
        stop();
        state = state === "conflict" ? state : "saved";
        drop();
        return;
      }
      keep(current, revision);
      // A retry in waiting will take the newest form, and a conflict waits for the user
      if (state !== "conflict" && !retrying()) {
        state = "pending";
        schedule();
      }
    },
    online(): void {
      if (retrying()) {
        attempts = 0;
        void send();
      }
    },
    /** Writes now: on a press of the button, and when the tab is hidden. */
    save(): void {
      attempts = 0;
      void send();
    },
    /** Waits until everything is written. False if it cannot be. */
    async flush(): Promise<boolean> {
      while (form() !== saved) {
        if (!(await send())) {
          return false;
        }
      }
      return true;
    },
    /** A form from the server, or a revision that unsaved changes were made on. */
    reset(next: T, nextRevision: number): void {
      generation++;
      stop();
      saved = next;
      revision = nextRevision;
      state = "saved";
      refused = [];
      attempts = 0;
    },
    /** The last write of a screen that goes away. A retry would write over what a new screen has loaded. */
    close(): void {
      closed = true;
      stop();
      void this.flush();
    }
  };
}

export type Autosave = ReturnType<typeof createAutosave>;
