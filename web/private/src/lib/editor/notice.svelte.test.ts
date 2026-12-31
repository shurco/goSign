import { flushSync, mount, unmount } from "svelte";
import { expect, it } from "vitest";
import { bar } from "@/ui/toast.svelte";
import PhoneNotice from "./PhoneNotice.svelte";

it("shows the address where the browser has no clipboard", async () => {
  // jsdom has none, as a page over plain HTTP has none
  const target = document.body.appendChild(document.createElement("div"));
  const component = mount(PhoneNotice, { target, props: { onsend: () => {} } });
  flushSync();
  [...target.querySelectorAll("button")].find((button) => button.textContent!.includes("Copy"))!.click();
  await Promise.resolve();
  expect(bar.notice?.message).toBe(location.href);
  void unmount(component);
  target.remove();
});
