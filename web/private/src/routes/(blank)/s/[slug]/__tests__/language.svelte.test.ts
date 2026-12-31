import { mount, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import { getLocale, setLocale } from "@/i18n/index.svelte";
import SigningPage from "../+page.svelte";

vi.mock("$app/state", () => ({ page: { params: { slug: "abc" }, url: new URL("http://localhost/s/abc") } }));

// The signer and the cabinet share the browser: a German signing link must not turn the cabinet German.
it("keeps the language of the signing page apart from the language of the cabinet", async () => {
  const stored = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => stored.set(key, value),
    removeItem: (key: string) => stored.delete(key)
  });
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("{}", { status: 404 }))
  );
  setLocale("ru");
  stored.set("signing_locale", "de");

  const component = mount(SigningPage, { target: document.body });
  await vi.waitFor(() => expect(getLocale()).toBe("de"));
  expect(stored.get("locale")).toBe("ru");

  unmount(component);
  expect(getLocale()).toBe("ru");
  expect(stored.get("locale")).toBe("ru");

  setLocale("en");
  vi.unstubAllGlobals();
});
