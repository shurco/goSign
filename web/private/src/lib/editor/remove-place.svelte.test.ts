import { describe, expect, it } from "vitest";
import { placeToRemove, removeSelected } from "./actions";
import { removePlace } from "./commands/places";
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

describe("the only place of a signature", () => {
  it.each(["signature", "initials", "stamp"] as const)("is not taken from a %s", (type) => {
    const editor = createEditor(form([field("a", type)]));
    editor.run(removePlace("a", 0));
    expect(editor.form.fields[0].places).toHaveLength(1);
  });

  it("is taken from another field, and one of two from a signature", () => {
    const editor = createEditor(form([field("a"), field("b", "signature", { places })]));
    editor.run(removePlace("a", 0));
    editor.run(removePlace("b", 0));
    expect(editor.form.fields.map((item) => item.places.length)).toEqual([0, 2]);
  });
});
