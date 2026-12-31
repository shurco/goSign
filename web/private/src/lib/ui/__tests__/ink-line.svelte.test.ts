import { flushSync, mount, unmount, type ComponentProps } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import type { InkStep } from "../ink";
import Field from "../Field.svelte";
import InkLine from "../InkLine.svelte";

let component: ReturnType<typeof mount>;

function show(props: ComponentProps<typeof InkLine>): HTMLElement {
  component = mount(InkLine, { target: document.body, props });
  flushSync();
  return document.querySelector<HTMLElement>(".ink")!;
}

const people: InkStep[] = [
  { label: "Anna", state: "done" },
  { label: "Mira", state: "next" },
  { label: " ", state: "waiting" }
];
const crowd = Array.from({ length: 12 }, (_, i): InkStep => ({ label: `P${i}`, state: i < 4 ? "done" : "waiting" }));

beforeEach(() => {
  // jsdom has no layout: every element is 600 px wide
  vi.spyOn(Element.prototype, "clientWidth", "get").mockReturnValue(600);
});

afterEach(() => {
  unmount(component);
  setLocale("en");
  vi.restoreAllMocks();
});

it("is one picture with a sentence for a screen reader", () => {
  const line = show({ steps: people, size: "band" });
  expect(line.getAttribute("role")).toBe("img");
  expect(line.getAttribute("aria-label")).toBe("Signed 1 of 3. Signed: Anna. Next: Mira");
});

it("shows the names, and words for an empty one", () => {
  const names = [...show({ steps: people, size: "band" }).querySelectorAll(".name")].map((n) => n.textContent?.trim());
  expect(names).toEqual(["Anna", "Mira", "No name"]);
});

it("counts instead of names when there are more than seven steps", () => {
  const line = show({ steps: crowd, size: "hero" });
  expect(line.querySelector(".name")).toBeNull();
  expect(line.textContent?.trim()).toBe("4 of 12");
});

it.each(["row", "band"] as const)("says a refusal in words in a %s", (size) => {
  setLocale("ru");
  const line = show({ steps: [people[0], { label: "Олег", state: "declined" }], size });
  expect(line.textContent).toContain("Отказ");
  expect(line.getAttribute("aria-label")).toContain("Отказ: Олег");
});

it("puts no words under a decoration", () => {
  const steps: InkStep[] = [...crowd, { label: "", state: "declined" }];
  expect(show({ steps, size: "band", names: false, label: "" }).textContent?.trim()).toBe("");
});

it("animates only the fresh step", () => {
  const line = show({ steps: people, size: "band", fresh: 0 });
  expect([...line.querySelectorAll("path")].map((path) => path.classList.contains("fresh"))).toEqual([
    true,
    false,
    false
  ]);
});

it("never draws a password: two passwords give the same line", () => {
  const drawn = ["secret", "another secret"].map((value) => {
    component = mount(Field, {
      target: document.body,
      props: { label: "Password", value, type: "password", ink: true }
    });
    flushSync();
    const d = document.querySelector("path")!.getAttribute("d");
    unmount(component);
    return d;
  });
  component = mount(InkLine, { target: document.body, props: { steps: people, size: "row" } });
  expect(drawn[0]).toBeTruthy();
  expect(drawn[0]).toBe(drawn[1]);
});
