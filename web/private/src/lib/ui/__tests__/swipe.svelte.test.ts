import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import Swipe from "../Swipe.svelte";

const WIDTH = 400;
const onswipe = vi.fn();
let row: HTMLLIElement;
let shown: ReturnType<typeof mount>;

function show(label?: string): void {
  row = document.body.appendChild(document.createElement("li"));
  row.innerHTML = '<a href="#x">Title</a><dialog><p>Sure?</p></dialog>';
  row.getBoundingClientRect = () => ({ width: WIDTH }) as DOMRect;
  shown = mount(Swipe, { target: row, props: { label, onswipe } });
  flushSync();
}

function point(type: string, x: number, y = 200, over: PointerEventInit = {}, target: Element = row): void {
  const init = { bubbles: true, pointerId: 1, pointerType: "touch", isPrimary: true, clientX: x, clientY: y };
  target.dispatchEvent(new PointerEvent(type, { ...init, ...over }));
  flushSync();
}

/** A finger that goes right from x=100 by the share of the width and lets go */
function pull(share: number, end = "pointerup"): void {
  point("pointerdown", 100);
  point("pointermove", 100 + WIDTH * share);
  point(end, 100 + WIDTH * share);
}

const line = () => row.querySelector<HTMLElement>(".swipe")!;

beforeEach(() => {
  onswipe.mockClear();
});

afterEach(() => {
  void unmount(shown);
  document.body.innerHTML = "";
});

it("does nothing at 39 % of the width", () => {
  show("Remind");

  pull(0.39);

  expect(onswipe).not.toHaveBeenCalled();
  expect(line().style.width).toBe("0px");
});

it("runs the action once at 41 % of the width", () => {
  show("Remind");

  pull(0.41);
  point("pointerup", 100 + WIDTH * 0.41);

  expect(onswipe).toHaveBeenCalledOnce();
});

it("follows the finger with the word of the action", () => {
  show("Remind");

  point("pointerdown", 100);
  point("pointermove", 220);

  expect(line().style.width).toBe("120px");
  expect(line().textContent?.trim()).toBe("Remind");
  expect(line().dataset.tone).toBe("ink");

  point("pointermove", 300);

  expect(line().dataset.tone).toBe("mint");
});

it("brings the row back on pointercancel, also past the threshold", () => {
  show("Remind");

  pull(0.8, "pointercancel");

  expect(onswipe).not.toHaveBeenCalled();
  expect(line().style.width).toBe("0px");
});

it("does nothing when the finger comes back before it lets go", () => {
  show("Remind");

  point("pointerdown", 100);
  point("pointermove", 400);
  point("pointermove", 150);
  point("pointerup", 150);

  expect(onswipe).not.toHaveBeenCalled();
});

it("leaves the left 24 px to the system gesture", () => {
  show("Remind");

  point("pointerdown", 23);
  point("pointermove", 323);
  point("pointerup", 323);

  expect(onswipe).not.toHaveBeenCalled();
  expect(line().style.width).toBe("0px");
});

it("gives way to a vertical scroll, also if the finger turns right later", () => {
  show("Remind");

  point("pointerdown", 100);
  point("pointermove", 105, 240);
  point("pointermove", 400, 240);
  point("pointerup", 400, 240);

  expect(onswipe).not.toHaveBeenCalled();
});

it.each([
  ["a mouse", { pointerType: "mouse" }],
  ["a second finger", { isPrimary: false }]
])("does not answer to %s", (_, over) => {
  show("Remind");

  point("pointerdown", 100, 200, over);
  point("pointermove", 400, 200, over);
  point("pointerup", 400, 200, over);

  expect(onswipe).not.toHaveBeenCalled();
});

it("does not move a row without an action", () => {
  show(undefined);

  pull(0.8);

  expect(onswipe).not.toHaveBeenCalled();
  expect(line().classList).not.toContain("on");
});

it("leaves a window of the row alone", () => {
  show("Remind");
  const inside = row.querySelector("p")!;

  point("pointerdown", 100, 200, {}, inside);
  point("pointermove", 400, 200, {}, inside);
  point("pointerup", 400, 200, {}, inside);

  expect(onswipe).not.toHaveBeenCalled();
});

it("takes the press that ends a pull away from what was under the finger", () => {
  show("Remind");
  const link = row.querySelector("a")!;
  const press = () => link.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 1 }));

  pull(0.1);

  expect(press()).toBe(false);
  expect(press()).toBe(true);
});
