import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { t } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import { logout, setAuthNavigate } from "@/utils/auth";
import ToastBar from "../ToastBar.svelte";
import { bar, deferred, dismiss, toast, undo } from "../toast.svelte";

let component: ReturnType<typeof mount>;

const action = (commit: () => Promise<unknown> = async () => {}) => ({
  message: "Deleted",
  apply: vi.fn(),
  revert: vi.fn(),
  commit: vi.fn(commit)
});

const wait = (ms: number) => vi.advanceTimersByTimeAsync(ms);
const region = () => document.querySelector<HTMLElement>(".toasts")!;
const button = (text: string) => [...region().querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!;

/** The tab goes to the background or comes back. */
function setHidden(hidden: boolean): void {
  Object.defineProperty(document, "hidden", { configurable: true, value: hidden });
  document.dispatchEvent(new Event("visibilitychange"));
}

beforeEach(() => {
  vi.useFakeTimers();
  component = mount(ToastBar, { target: document.body });
  flushSync();
});

afterEach(() => {
  undo();
  dismiss();
  setHidden(false);
  region().dispatchEvent(new Event("pointerleave"));
  unmount(component);
  vi.useRealTimers();
});

it("changes the screen at once and does not send what is taken back on the 7th second", async () => {
  const removal = action();
  deferred(removal);
  flushSync();
  expect(removal.apply).toHaveBeenCalledOnce();

  await wait(7000);
  button(t("toast.undo")).click();
  await wait(10_000);

  expect(removal.revert).toHaveBeenCalledOnce();
  expect(removal.commit).not.toHaveBeenCalled();
  expect(bar.undo).toBeNull();
});

it("sends once on the 8th second, with a request that may outlive the page", async () => {
  const removal = action();
  deferred(removal);

  await wait(7999);
  expect(removal.commit).not.toHaveBeenCalled();
  await wait(1);
  await wait(10_000);

  expect(removal.commit).toHaveBeenCalledExactlyOnceWith({ keepalive: true });
  expect(removal.revert).not.toHaveBeenCalled();
});

it("brings the row back and says why if the server refuses", async () => {
  const removal = action(async () => {
    throw new ApiError(409, "raw server text", "last_owner");
  });
  deferred(removal);
  await wait(8000);

  expect(removal.revert).toHaveBeenCalledOnce();
  expect(bar.notice).toEqual({ message: t("apiErrors.last_owner"), error: true });
  await wait(60_000);
  expect(bar.notice).not.toBeNull();
});

it.each([
  ["focus", () => button(t("toast.undo")).focus(), () => button(t("toast.undo")).blur()],
  [
    "the pointer",
    () => region().dispatchEvent(new Event("pointerenter")),
    () => region().dispatchEvent(new Event("pointerleave"))
  ],
  ["a tab in the background", () => setHidden(true), () => setHidden(false)]
])("stands still under %s and then goes on from the same place", async (_name, start, stop) => {
  const removal = action();
  deferred(removal);
  flushSync();

  await wait(5000);
  start();
  await wait(60_000);
  expect(removal.commit).not.toHaveBeenCalled();

  stop();
  await wait(2999);
  expect(removal.commit).not.toHaveBeenCalled();
  await wait(1);
  expect(removal.commit).toHaveBeenCalledOnce();
});

it("sends a change that must not wait as soon as the tab is hidden", () => {
  const removal = { ...action(), sendOnHide: true };
  deferred(removal);

  setHidden(true);

  expect(removal.commit).toHaveBeenCalledExactlyOnceWith({ keepalive: true });
  expect(bar.undo).toBeNull();
});

it("does not stay still after the focused button is gone", async () => {
  deferred(action());
  flushSync();
  button(t("toast.undo")).focus();
  button(t("toast.undo")).click();
  flushSync();

  const next = action();
  deferred(next);
  await wait(8000);

  expect(next.commit).toHaveBeenCalledOnce();
});

it("sends the first at once when a second one comes, and shows one bar", async () => {
  const first = action();
  const second = { ...action(), message: "Removed" };
  deferred(first);
  deferred(second);
  flushSync();

  expect(first.commit).toHaveBeenCalledOnce();
  expect(second.commit).not.toHaveBeenCalled();
  expect(region().querySelectorAll(".toast")).toHaveLength(1);
  expect(region().textContent).toContain("Removed");
});

it("sends at once when the page is closed", () => {
  const removal = action();
  deferred(removal);

  window.dispatchEvent(new Event("pagehide"));

  expect(removal.commit).toHaveBeenCalledExactlyOnceWith({ keepalive: true });
});

it("sends before the session ends", async () => {
  setAuthNavigate(vi.fn());
  const removal = action();
  deferred(removal);

  await logout();

  expect(removal.commit).toHaveBeenCalledOnce();
});

it("takes a message away by itself, unless it has to be read", async () => {
  toast("Saved");
  await wait(3500);
  expect(bar.notice).toBeNull();

  toast("Links were removed", { keep: true });
  await wait(60_000);
  flushSync();
  region().querySelector("button")!.click();
  expect(bar.notice).toBeNull();
});

it("keeps the way back while a message is shown", async () => {
  const removal = action();
  deferred(removal);
  toast("Saved");
  flushSync();

  button(t("toast.undo")).click();

  expect(removal.revert).toHaveBeenCalledOnce();
});
