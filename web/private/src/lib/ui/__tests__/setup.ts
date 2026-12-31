// What jsdom does not have and the shared components need. The dialog does here what browsers do:
// showModal() remembers the focus and takes it, Esc asks with `cancel` and closes, close() returns the focus.

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

// Node 25 and later have a localStorage of their own, undefined without a file for it, and vitest
// leaves it in place of the one of jsdom.
if (!globalThis.localStorage) {
  const { jsdom } = globalThis as unknown as { jsdom: { window: Window } };
  Object.defineProperty(globalThis, "localStorage", {
    value: jsdom.window.localStorage,
    configurable: true,
    writable: true
  });
}

const openers = new WeakMap<HTMLDialogElement, Element | null>();

function onEscape(this: HTMLDialogElement, event: KeyboardEvent): void {
  if (event.key === "Escape" && this.dispatchEvent(new Event("cancel", { cancelable: true }))) {
    this.close();
  }
}

HTMLDialogElement.prototype.showModal = function () {
  openers.set(this, document.activeElement);
  this.open = true;
  this.addEventListener("keydown", onEscape);
  this.querySelector<HTMLElement>("input, textarea, select, button")?.focus();
};

HTMLDialogElement.prototype.close = function () {
  if (!this.open) {
    return;
  }
  this.open = false;
  this.removeEventListener("keydown", onEscape);
  (openers.get(this) as HTMLElement | null)?.focus();
  queueMicrotask(() => this.dispatchEvent(new Event("close")));
};
