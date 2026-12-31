import { flushSync, mount, unmount } from "svelte";
import { expect, it } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import type { Autosave } from "./autosave.svelte";
import SaveButton from "./SaveButton.svelte";

it("leaves the word that all is saved to the line beside it", () => {
  setLocale("en");
  const autosave = { state: "saved", writing: false, save: () => {} } as unknown as Autosave;
  const button = mount(SaveButton, { target: document.body, props: { autosave } });
  flushSync();

  const found = document.querySelector("button")!;
  expect(found.textContent!.trim()).toBe("Save");
  expect(found.disabled).toBe(true);
  unmount(button);
});
