import { flushSync, mount, unmount } from "svelte";
import { expect, it } from "vitest";
import { TYPE_ICONS } from "@/editor/types/icons";
import Icon from "../Icon.svelte";

function render(name: string): SVGSVGElement | null {
  const target = document.createElement("div");
  const icon = mount(Icon, { target, props: { name, size: 18 } });
  flushSync();
  const svg = target.querySelector("svg");
  unmount(icon);
  return svg;
}

// The names that the screens write out, besides those of the types of fields
const NAMES = "arrow-back-up arrow-forward-up arrow-left chevron-down chevron-up copy folder minus plus settings x";

it.each([...Object.values(TYPE_ICONS), ...NAMES.split(" ")])("draws %s at the asked size", (name) => {
  const svg = render(name);

  expect(svg?.getAttribute("width")).toBe("18");
  expect(svg?.getAttribute("height")).toBe("18");
  expect(svg?.getAttribute("aria-hidden")).toBe("true");
  expect(svg?.querySelector("path")).not.toBeNull();
});
