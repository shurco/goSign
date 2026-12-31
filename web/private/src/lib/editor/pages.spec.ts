import { describe, expect, it } from "vitest";
import { removePage } from "./commands/pages";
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
