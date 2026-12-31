// Undo and redo over whole states. The states share what did not change, so a step is cheap.

export const HISTORY_DEPTH = 100;

/** Steps with the same key that follow each other within `within` ms become one step. */
export interface Merge {
  key: string;
  within?: number;
}

export class History<T> {
  #past: T[] = [];
  #future: T[] = [];
  #last: { key: string; at: number } | null = null;

  get canUndo(): boolean {
    return this.#past.length > 0;
  }

  get canRedo(): boolean {
    return this.#future.length > 0;
  }

  /** Keeps the state that a change is about to replace. */
  record(before: T, merge?: Merge, now = Date.now()): void {
    const joins =
      merge !== undefined && this.#last?.key === merge.key && now - this.#last.at <= (merge.within ?? Infinity);
    this.#future = [];
    this.#last = merge ? { key: merge.key, at: now } : null;
    if (joins) {
      return;
    }
    this.#past.push(before);
    if (this.#past.length > HISTORY_DEPTH) {
      this.#past.shift();
    }
  }

  /** The next change is a step of its own, whatever its key is. */
  seal(): void {
    this.#last = null;
  }

  undo(current: T): T | null {
    return this.#travel(this.#past, this.#future, current);
  }

  redo(current: T): T | null {
    return this.#travel(this.#future, this.#past, current);
  }

  #travel(from: T[], to: T[], current: T): T | null {
    const state = from.pop();
    if (state === undefined) {
      return null;
    }
    to.push(current);
    this.#last = null;
    return state;
  }

  clear(): void {
    this.#past = [];
    this.#future = [];
    this.#last = null;
  }
}
