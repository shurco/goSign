// The draft on the server. Requests go one after another, so a late one never replaces a newer one.
import type { Answers } from "@/editor/rules";
import { ApiError } from "@/services/api";

/** A busy server is asked again after this long */
export const RETRY_MS = 15_000;

interface Options {
  /** The answers as they are now */
  collect: () => Answers;
  send: (values: Answers, leaving?: boolean) => Promise<void>;
  /** What the server has, if it is not what the page starts with */
  stored?: Answers;
  /** The server answered and refused, for example because the document is closed */
  refused: (error: unknown) => void;
}

export class Draft {
  /** The server has not taken the answers yet: they are only on this screen */
  offline = $state(false);
  private kept: string;
  private running: Promise<void> | null = null;
  private stopped = false;
  private retry: ReturnType<typeof setTimeout> | undefined;

  constructor(private options: Options) {
    this.kept = JSON.stringify(options.stored ?? options.collect());
  }

  /** Resolves once the server has the answers as they are now, or has not taken them. */
  save(): Promise<void> {
    // A running loop takes the newest answers
    this.running ??= this.sendChanges().finally(() => (this.running = null));
    return this.running;
  }

  private async sendChanges(): Promise<void> {
    while (!this.stopped) {
      const body = JSON.stringify(this.options.collect());
      if (body === this.kept) {
        break;
      }
      try {
        await this.options.send(JSON.parse(body));
        this.kept = body;
        this.offline = false;
      } catch (error) {
        this.fail(error);
        break;
      }
    }
  }

  private fail(error: unknown): void {
    const busy = error instanceof ApiError && (error.status === 429 || error.status >= 500);
    if (error instanceof TypeError || busy) {
      this.offline = true; // fetch throws a TypeError when it gets no answer
      if (busy) {
        clearTimeout(this.retry);
        this.retry = setTimeout(() => void this.save(), RETRY_MS);
      }
    } else {
      this.options.refused(error);
    }
  }

  /** The page is going away: sends at once, also while another request is on its way. */
  flush(): void {
    if (this.stopped) {
      return;
    }
    const values = this.options.collect();
    if (JSON.stringify(values) !== this.kept) {
      this.options.send(values, true).catch(() => {});
    }
  }

  stop(): void {
    this.stopped = true;
    clearTimeout(this.retry);
  }

  /** Watches for the page being left and the connection coming back. */
  listen(): () => void {
    const hidden = () => document.visibilityState === "hidden" && this.flush();
    const leaving = () => this.flush();
    const online = () => void this.save();
    document.addEventListener("visibilitychange", hidden);
    window.addEventListener("pagehide", leaving);
    window.addEventListener("online", online);
    return () => {
      document.removeEventListener("visibilitychange", hidden);
      window.removeEventListener("pagehide", leaving);
      window.removeEventListener("online", online);
    };
  }
}
