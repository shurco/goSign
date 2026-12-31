import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import EmptyCabinet from "../EmptyCabinet.svelte";

const goto = vi.hoisted(() => vi.fn());
const apiPost = vi.hoisted(() => vi.fn());

vi.mock("$app/navigation", () => ({ goto }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiPost
}));

let shown: ReturnType<typeof mount> | undefined;

function open(canCreate: boolean): void {
  shown = mount(EmptyCabinet, { target: document.body, props: { canCreate, organization: "Studio" } });
  flushSync();
}

beforeEach(() => {
  vi.clearAllMocks();
  setLocale("en");
});

afterEach(() => {
  if (shown) {
    unmount(shown);
  }
  shown = undefined;
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

it("makes an ordinary template of the sample and opens its editor", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("%PDF-1.7")));
  apiPost.mockResolvedValue({ data: { id: "t1" } });
  open(true);

  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Try the sample")!.click();
  await vi.waitFor(() => expect(goto).toHaveBeenCalledExactlyOnceWith("/templates/t1/edit"));

  const [path, form] = apiPost.mock.calls[0] as [string, FormData];
  expect(path).toBe("/templates/from-file");
  expect(form.get("name")).toBe("Sample: non-disclosure agreement");
  expect((form.get("file") as File).type).toBe("application/pdf");
});

it("gives a viewer only the words about waiting", () => {
  open(false);

  expect(document.querySelector('input[type="file"]')).toBeNull();
  expect(document.querySelector("button")).toBeNull();
  expect(document.body.textContent).toContain("You are a viewer in Studio.");
});
