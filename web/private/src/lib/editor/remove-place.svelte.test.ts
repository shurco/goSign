import { describe, expect, it } from "vitest";
import { placeToRemove, removeSelected } from "./actions";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { field, form, place } from "./testing";

const places = [place({ x: 0.1 }), place({ x: 0.3 }), place({ x: 0.5, page_id: "p2" })];

function setup() {
  const editor = createEditor(form([field("a", "text", { places }), field("b")]));
  return { editor, screen: new Screen() };
}

describe("the cross of a field with several places", () => {
  it("takes the pressed one and clears the selection, in one step", () => {
    const { editor, screen } = setup();
    const other = editor.form.fields[1];
    screen.pressed = { fieldId: "a", index: 1 };
    editor.select(["a"]);
    removeSelected(editor, screen);
    expect(editor.form.fields[0].places.map((item) => item.x)).toEqual([0.1, 0.5]);
    expect(editor.form.fields[1]).toBe(other);
    expect(editor.selection).toEqual([]);
    expect(screen.spoken).not.toBe("");
    removeSelected(editor, screen);
    expect(editor.form.fields[0].places).toHaveLength(2);
    editor.undo();
    expect(editor.form.fields[0].places).toEqual(places);
  });

  it("removes the field with one place, and all of several selected ones", () => {
    const { editor, screen } = setup();
    editor.select(["b"]);
    expect(placeToRemove(editor, screen)).toBeNull();
    removeSelected(editor, screen);
    expect(editor.form.fields.map((item) => item.id)).toEqual(["a"]);
    editor.undo();
    editor.select(["a", "b"]);
    removeSelected(editor, screen);
    expect(editor.form.fields).toEqual([]);
  });
});
