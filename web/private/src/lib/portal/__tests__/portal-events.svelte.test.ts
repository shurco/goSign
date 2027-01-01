// What the page tells the site around its frame, and what it keeps in its address for that.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import EmbedPage from "../../../routes/(blank)/embed/[token]/+page.svelte";
import SignPage from "../../../routes/(blank)/s/[token]/+page.svelte";
import { PortalState } from "../state.svelte";
import * as router from "./history.svelte";
import { field, form } from "./form";
import { close, open, tap } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => {
  const { screen } = await import("./history.svelte");
  return {
    page: {
      params: { token: "secret" },
      get state() {
        return screen.state;
      }
    }
  };
});

const HASH = "#origin=https%3A%2F%2Fapp.example.com";
const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form(field("city"))
};

let served: object = data;

beforeEach(() => {
  vi.useFakeTimers();
  router.reset();
  served = data;
  vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify({ success: true, data: served }))));
  location.hash = HASH;
});

afterEach(() => {
  close();
  location.hash = "";
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("keeps the fragment in every entry of the history, so a reloaded frame still knows its parent", async () => {
  await open();
  await tap("Start");

  expect(router.urls.length).toBeGreaterThan(0);
  expect(router.urls.every((url) => url === HASH)).toBe(true);
});

it.each([
  [false, ["signed"]],
  [true, ["signed", "completed"]]
])("tells that the signer has signed, completed %s", (completed, events) => {
  const emit = vi.fn();
  const portal = new PortalState("secret", emit);
  portal.data = data as never;

  portal.signed({ signed_at: "2027-01-01T00:00:00Z", completed } as never);

  expect(emit.mock.calls.map(([event]) => event.type)).toEqual(events);
});

it("tells that the signer has declined", () => {
  const emit = vi.fn();
  const portal = new PortalState("secret", emit);
  portal.data = data as never;

  portal.declined();

  expect(emit).toHaveBeenCalledExactlyOnceWith({ type: "declined" });
});

it.each([
  ["/embed/", EmbedPage, ["ready", "expired"]],
  ["/s/", SignPage, []]
])("posts to the page around %s", async (_path, component, events) => {
  served = { ...data, state: "expired", form: undefined };
  const parent = { postMessage: vi.fn() };
  vi.stubGlobal("parent", parent);

  const mounted = mount(component, { target: document.body });
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
  const told = parent.postMessage.mock.calls.map(([message]) => message.type);
  unmount(mounted);

  expect(told.filter((type) => type !== "resize")).toEqual(events);
});
