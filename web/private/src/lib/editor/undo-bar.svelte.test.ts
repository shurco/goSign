// The bar of a removal does not lie under a message at the bottom of the screen.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it } from "vitest";
import { bar } from "@/ui/toast.svelte";
import { createEditor } from "./state.svelte";
import { field, form } from "./testing";
import UndoBar from "./UndoBar.svelte";

afterEach(() => {
  bar.height = 0;
});

it("stands above the messages", () => {
  const editor = createEditor(form([field("a")]));
  const target = document.body.appendChild(document.createElement("div"));
  const component = mount(UndoBar, { target, props: { editor, removal: { message: "Removed", form: editor.form } } });
  const offset = () => target.querySelector<HTMLElement>(".bar")!.style.getPropertyValue("--toasts");
  flushSync();
  expect(offset()).toBe("0px");
  bar.height = 52;
  flushSync();
  expect(offset()).toBe("62px");
  void unmount(component);
  target.remove();
});
