import { describe, expect, it } from "vitest";
import { movePage, removePage } from "./commands/pages";
import { createEditor } from "./state.svelte";
import { field, form } from "./testing";

describe("the only page", () => {
  const one = () =>
    form([field("a"), field("f", "file", { places: [] })], {
      pages: [{ id: "p1", file_id: "file-p1", name: "p1", sha256: "ab" }]
    });

  it("can be removed, and undo brings everything back", () => {
    const editor = createEditor(one());
    const before = editor.form;
    editor.run(removePage("p1"));
    expect(editor.form.pages).toEqual([]);
    expect(editor.form.fields.map((item) => item.id)).toEqual(["f"]);
    editor.undo();
    expect(editor.form).toBe(before);
    editor.redo();
    expect(editor.form.pages).toEqual([]);
  });
});

describe("moving pages in a circle", () => {
  const pages = ["a", "b", "c"].map((id) => ({ id, file_id: id, name: id, sha256: "ab" }));
  const order = (made: ReturnType<typeof form>) => made.pages.map((page) => page.id);

  it.each([
    ["a", -1, ["b", "c", "a"]],
    ["c", 1, ["c", "a", "b"]],
    ["b", -1, ["b", "a", "c"]],
    ["b", 1, ["a", "c", "b"]]
  ] as const)("moves %s by %i", (id, shift, expected) => {
    expect(order(movePage(id, shift)(form([], { pages })))).toEqual(expected);
  });

  it("leaves a single page where it is", () => {
    const one = form([], { pages: pages.slice(0, 1) });
    expect(movePage("a", 1)(one)).toBe(one);
  });
});
