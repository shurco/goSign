import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { createFiles } from "./files.svelte";
import { field, form } from "./testing";
import TryRules from "./TryRules.svelte";

afterEach(() => void vi.unstubAllGlobals());

it("starts with the values of the author", () => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    }
  );
  HTMLDialogElement.prototype.showModal ??= () => {};
  HTMLDialogElement.prototype.close ??= () => {};
  const when = [{ field_id: "a", op: "equals" as const, value: "yes" }];
  const made = form([
    field("a", "text", { default: "yes" }),
    field("b", "text", { name: "Deposit", rules: [{ action: "show", match: "all", when }] })
  ]);
  const target = document.body.appendChild(document.createElement("div"));
  const files = createFiles([], async () => []);
  const component = mount(TryRules, { target, props: { form: made, files, onclose: () => {} } });
  flushSync();
  expect(target.textContent).toContain("Deposit");
  void unmount(component);
  target.remove();
});
