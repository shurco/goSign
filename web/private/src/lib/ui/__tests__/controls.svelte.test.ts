import { createRawSnippet, flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import Button from "../Button.svelte";
import Choice from "../Choice.svelte";
import FileDrop from "../FileDrop.svelte";

let component: ReturnType<typeof mount>;
const children = createRawSnippet(() => ({ render: () => "<span>Send</span>" }));

afterEach(() => unmount(component));

it("does not answer to a second press and does not send the form again while busy", () => {
  const onclick = vi.fn();
  const form = document.body.appendChild(document.createElement("form"));
  const onsubmit = vi.fn((event: Event) => event.preventDefault());
  form.addEventListener("submit", onsubmit);
  const props = $state({ busy: false, type: "submit" as const, onclick, children });
  component = mount(Button, { target: form, props });
  const button = form.querySelector("button")!;

  button.click();
  props.busy = true;
  flushSync();
  button.click();

  expect(onclick).toHaveBeenCalledOnce();
  expect(onsubmit).toHaveBeenCalledOnce();
  expect(button.disabled).toBe(false); // a disabled button loses the focus
  form.remove();
});

it("is a link when it has an address", () => {
  component = mount(Button, { target: document.body, props: { href: "/documents", kind: "small", children } });
  expect(document.querySelector("a")?.getAttribute("href")).toBe("/documents");
  expect(document.querySelector("button")).toBeNull();
});

it("chooses one of the options", () => {
  const props = $state({
    label: "Order",
    value: "new",
    options: [
      { value: "new", label: "New first" },
      { value: "name", label: "By name" }
    ]
  });
  component = mount(Choice, { target: document.body, props });
  flushSync();
  const radios = [...document.querySelectorAll<HTMLInputElement>("input[type=radio]")];
  expect(radios.map((radio) => radio.checked)).toEqual([true, false]);

  radios[1].click();
  flushSync();
  expect(props.value).toBe("name");
});

// A browser leaves an option that is half hidden in a scrolling row where it is
it("scrolls the option that gets the focus into view", () => {
  const scrolled = vi.fn();
  Element.prototype.scrollIntoView = function (this: Element, to?: unknown) {
    scrolled(this.textContent?.trim(), to);
  };
  const options = [
    { value: "all", label: "All" },
    { value: "draft", label: "Drafts" }
  ];
  component = mount(Choice, { target: document.body, props: { label: "Group", value: "all", options, kind: "tags" } });
  flushSync();

  document.querySelector<HTMLInputElement>('input[value="draft"]')!.focus();

  expect(scrolled).toHaveBeenCalledExactlyOnceWith("Drafts", { block: "nearest", inline: "nearest" });
});

it("gives the chosen file and lets the same one be chosen again", () => {
  const onfile = vi.fn();
  component = mount(FileDrop, { target: document.body, props: { accept: ".pdf", label: "Drop a PDF", onfile } });
  const input = document.querySelector<HTMLInputElement>("input[type=file]")!;
  const file = new File(["%PDF-"], "contract.pdf", { type: "application/pdf" });
  const clear = vi.fn();
  Object.defineProperty(input, "files", { value: [file] });
  Object.defineProperty(input, "value", { set: clear, get: () => "" });

  input.dispatchEvent(new Event("change", { bubbles: true }));
  expect(onfile).toHaveBeenCalledExactlyOnceWith(file);
  expect(clear).toHaveBeenCalledWith("");
});
