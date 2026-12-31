import { mount, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import PhoneNotice from "./PhoneNotice.svelte";

// A page over plain HTTP has no clipboard: the button would only report an error
it.each([
  [undefined, false],
  [{ writeText: vi.fn() }, true]
])("offers to copy the address only with a clipboard: %o", (clipboard, offered) => {
  vi.stubGlobal("navigator", { clipboard });
  const shown = mount(PhoneNotice, { target: document.body, props: { onsend: vi.fn() } });

  expect(document.body.textContent!.includes("Copy the link to the editor")).toBe(offered);

  unmount(shown);
  vi.unstubAllGlobals();
});
