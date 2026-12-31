import { describe, expect, it } from "vitest";
import { canBeUnplaced } from "./commands/factory";
import { FIELD_TYPES } from "./form";
import { createPlacing } from "./placing";
import { problemsOf } from "./problems";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { form } from "./testing";

const page = { id: "p1", ratio: Math.SQRT2 };
const at = { x: 0.5, y: 0.5 };

function setup() {
  const editor = createEditor(form());
  const screen = new Screen();
  return { editor, screen, placing: createPlacing(editor, screen) };
}

describe("a field without a place", () => {
  it("is not offered for a signature, initials and a stamp", () => {
    expect(FIELD_TYPES.filter((type) => !canBeUnplaced(type))).toEqual(["signature", "initials", "stamp"]);
  });

  it.each(FIELD_TYPES.filter(canBeUnplaced))("is one field with a warning, but for a file: %s", (type) => {
    const { editor, screen, placing } = setup();
    screen.armed = type;
    placing.unplaced(type);
    const [made, ...others] = editor.form.fields;
    expect(others).toEqual([]);
    expect(made.places).toEqual([]);
    expect(problemsOf(made).includes("field_without_place")).toBe(type !== "file");
    expect(editor.selection).toEqual([made.id]);
    expect(screen.armed).toBeNull();
    editor.undo();
    expect(editor.canUndo).toBe(false);
  });

  it("gets its place from the next click and stays the same field", () => {
    const { editor, screen, placing } = setup();
    placing.unplaced("cells");
    const [{ id }] = editor.form.fields;
    screen.armFor(editor.form.fields[0]);
    placing.stroke(page, at, at, true);
    expect(editor.form.fields.map((field) => field.id)).toEqual([id]);
    expect(editor.form.fields[0].places).toMatchObject([{ page_id: "p1", cells: 10 }]);
    expect(screen.armed).toBeNull();
  });

  it("stays without a place when the choice is taken back", () => {
    const { editor, screen, placing } = setup();
    placing.unplaced("text");
    screen.armFor(editor.form.fields[0]);
    screen.armed = null;
    expect(screen.armedField).toBeUndefined();
    expect(editor.form.fields[0].places).toEqual([]);
  });
});
