import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import Registration from "../registration/+page.svelte";
import { pageForm, settle } from "./answers";

const apiPut = vi.fn(async (_path: string, _body: object) => ({ data: {} }));

vi.mock("$app/navigation", () => ({ goto: vi.fn(), beforeNavigate: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => ({ data: { mode: "invite" } }),
  apiPut: (path: string, body: object) => apiPut(path, body)
}));

let page: ReturnType<typeof mount>;

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("opens the registration when saved", async () => {
  page = mount(Registration, { target: document.body });
  await settle();

  const box = document.querySelector<HTMLInputElement>('input[role="switch"]')!;
  expect(box.checked).toBe(false);
  box.click();
  flushSync();
  expect(apiPut).not.toHaveBeenCalled();

  pageForm()!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  expect(apiPut).toHaveBeenCalledExactlyOnceWith("/server/settings/registration", { mode: "open" });
});
