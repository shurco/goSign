import { describe, expect, it } from "vitest";
import { addFields, changeType, moveField, removeFields, updateField, type Command } from "./commands/fields";
import { removePage } from "./commands/pages";
import { addRole, moveRole, removeRole } from "./commands/people";
import { setPlaces } from "./commands/places";
import { createEditor } from "./state.svelte";
import { field, form, place } from "./testing";

/** A repeatable source of numbers, so a failure can be run again. */
function random(seed: number): () => number {
  return () => {
    seed = (seed * 48271) % 2147483647;
    return seed / 2147483647;
  };
}

function commandsOf(next: () => number): () => Command {
  let made = 0;
  const pick = <T>(list: readonly T[]) => list[Math.floor(next() * list.length)];
  return () => (current) => {
    const id = pick(current.fields)?.id ?? "none";
    const role = pick(current.roles).id;
    const commands: Command[] = [
      addFields([field(`new${made++}`, "text", { role_id: role })]),
      removeFields([id]),
      updateField(id, { name: `name ${made++}` }),
      changeType(id, pick(["number", "checkbox", "radio", "cells"] as const)),
      moveField(id, pick(current.fields)?.id ?? "none"),
      setPlaces(id === "none" ? [] : [{ fieldId: id, index: 0, place: place({ x: next() / 2 }) }]),
      addRole({ id: `role${made++}`, name: "x" }),
      removeRole(role),
      moveRole(role, 1),
      removePage(pick(current.pages)?.id ?? "none")
    ];
    return pick(commands)(current);
  };
}

describe("createEditor", () => {
  it("returns to the first form after 100 undos and to the last one after 100 redos", () => {
    const first = form([field("a"), field("b", "date", { places: [place({ page_id: "p2" })] })]);
    const editor = createEditor(first);
    const command = commandsOf(random(7));
    for (let steps = 0; steps < 100;) {
      if (editor.run(command())) {
        steps++;
      }
    }
    const last = editor.form;
    for (let i = 0; i < 100; i++) {
      editor.undo();
    }
    expect(editor.form).toEqual(first);
    for (let i = 0; i < 100; i++) {
      editor.redo();
    }
    expect(editor.form).toEqual(last);
  });

  it("gives back the selection with the fields of a removed page", () => {
    const editor = createEditor(form([field("a")]));
    editor.select(["a"]);
    editor.run(removePage("p1"));
    expect(editor.selection).toEqual([]);
    editor.undo();
    expect(editor.selection).toEqual(["a"]);
    expect(editor.reveal?.fieldId).toBe("a");
  });

  it("puts the fields of a removed signer back to their places in the list", () => {
    const list = [field("a"), field("b", "text", { role_id: "r2" }), field("c")];
    const editor = createEditor(form(list));
    editor.run(removeRole("r1"));
    expect(editor.form.fields.map((item) => item.id)).toEqual(["b"]);
    editor.undo();
    expect(editor.form.fields.map((item) => item.id)).toEqual(["a", "b", "c"]);
    expect(editor.form.roles.map((role) => role.id)).toEqual(["r1", "r2"]);
  });

  it("gives a form without signers one", () => {
    expect(createEditor(form([], { roles: [] })).form.roles).toHaveLength(1);
  });
});
