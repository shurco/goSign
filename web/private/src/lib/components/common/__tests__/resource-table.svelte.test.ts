import { flushSync, mount, unmount } from "svelte";
import { expect, it } from "vitest";
import ResourceTable from "../ResourceTable.svelte";

const columns = [
  { key: "name", label: "Name", sortable: true },
  { key: "note", label: "Note" }
];
const data = [
  { id: "1", name: "beta", note: "" },
  { id: "2", name: "alpha", note: "" }
];

it("changes the order of the rows with a button in the header", () => {
  const table = mount(ResourceTable, { target: document.body, props: { data, columns, hasActions: false } });
  const names = () => [...document.querySelectorAll("tbody tr td:first-child")].map((cell) => cell.textContent?.trim());
  const button = document.querySelector<HTMLButtonElement>("th button")!;

  button.click();
  flushSync();
  expect(names()).toEqual(["alpha", "beta"]);
  expect(button.closest("th")?.getAttribute("aria-sort")).toBe("ascending");

  button.click();
  flushSync();
  expect(names()).toEqual(["beta", "alpha"]);
  expect(document.querySelectorAll("th button")).toHaveLength(1);

  unmount(table);
});
