import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import DrawPad from "../DrawPad.svelte";
import type { Strokes } from "../stroke";

let pad: ReturnType<typeof mount>;

function draw(strokes: Strokes): void {
  setLocale("en");
  pad = mount(DrawPad, { target: document.body, props: { strokes, onchange: () => {}, onend: () => {} } });
  flushSync();
}

const lines = () => [...document.querySelectorAll("path:not(.base)")].map((path) => path.getAttribute("d"));

afterEach(() => unmount(pad));

it("invites to sign while nothing is drawn", () => {
  draw({ width: 0, lines: [] });
  expect(document.body.textContent).toContain("Sign here");
});

it("draws a dot where it was touched, with no line of its own", () => {
  draw({ width: 300, lines: [[{ x: 0.5, y: 0.2 }]] });
  expect(lines()).toEqual(["M0.5 0.2L0.5 0.2"]);
  expect(document.body.textContent).not.toContain("Sign here");
});
