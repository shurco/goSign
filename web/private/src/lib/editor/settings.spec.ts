import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { DEFAULT_CELLS } from "./commands/factory";
import { changeType } from "./commands/fields";
import { addOptions } from "./commands/options";
import { checkFor, patternError, PRESETS } from "./checks";
import type { Field, FieldType } from "./form";
import { problemsOf } from "./problems";
import { createEditor } from "./state.svelte";
import { field, form, place } from "./testing";

/** One field of every type with its settings, as the editor writes it. The server can read the same file. */
const file = resolve(import.meta.dirname, "../../../../../fixtures/editor-fields.json");
const examples = JSON.parse(readFileSync(file, "utf8")) as Field[];

describe("settings", () => {
  it.each(examples)("$type has nothing that the server refuses to send", (example) => {
    expect(problemsOf(example)).toEqual([]);
  });

  it("has an example of every type", () => {
    expect(new Set(examples.map((example) => example.type)).size).toBe(14);
  });

  it("makes five options of five pasted lines", () => {
    const editor = createEditor(form([field("a", "select", { options: [] })]));
    editor.run(addOptions("a", ["1", "2", "3", "4", "5"]));
    expect(editor.form.fields[0].options.map((option) => option.label)).toEqual(["1", "2", "3", "4", "5"]);
  });

  it("gives cells to a place that came from the server without them", () => {
    const editor = createEditor(form([field("a", "text", { places: [place({ option_id: "", cells: 0 })] })]));
    editor.run(changeType("a", "cells"));
    expect(editor.form.fields[0].places[0].cells).toBe(DEFAULT_CELLS);
  });

  it("refuses what RE2 cannot read", () => {
    expect(patternError("^(?=.*\\d).+$")).toBe("lookaround");
    expect(patternError("(a)\\1")).toBe("backreference");
    expect(patternError("(")).toBe("syntax");
    expect(["a{1,2000}", "a{1001}", "\\u0041", "\\cA", "[^]"].map(patternError)).toEqual(Array(5).fill("syntax"));
    expect(["a{1000}", "\\\\u", "[^\\]]", "\\{2000\\}"].map(patternError)).toEqual(Array(4).fill(""));
    expect(Object.values(PRESETS).map(patternError)).toEqual(Object.values(PRESETS).map(() => ""));
  });

  it.each([
    ["field_without_options", field("a", "radio", { options: [] })],
    ["field_without_cells", field("a", "cells")],
    ["invalid_limits", field("a", "number", { check: { ...checkFor("none"), min: 2, max: 1 } })],
    ["invalid_default", field("a", "number", { read_only: true, default: "x" })],
    ["read_only_without_value", field("a", "text", { read_only: true })]
  ] as const)("tells %s before sending", (problem, broken) => {
    expect(problemsOf(broken)).toContain(problem);
  });
});

describe("a change of the type", () => {
  const retype = (from: FieldType, to: FieldType) => {
    const editor = createEditor(form([field("a", from, { default: "Ivan" })]));
    editor.run(changeType("a", to));
    return editor.form.fields[0].default;
  };

  it.each(["signature", "initials", "stamp", "image", "file"] as const)("takes no typed text into a %s", (type) => {
    expect(retype("text", type)).toBe("");
  });

  it.each(["number", "cells", "phone"] as const)("keeps the text for a %s", (type) => {
    expect(retype("text", type)).toBe("Ivan");
  });
});
