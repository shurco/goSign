// Fields that come with the pages of a file with a PDF form or tags.
import { describe, expect, it } from "vitest";
import { addPages } from "./commands/pages";
import { createEditor } from "./state.svelte";
import { field, form } from "./testing";

const page = { id: "p3", file_id: "file-p3", name: "", sha256: "ab" };

describe("imported fields", () => {
  it("go to the first signer with their pages, and undo takes both back", () => {
    const editor = createEditor(form([field("a")]));
    const before = editor.form;
    editor.run(addPages([page], [field("b", "text", { role_id: "" })]));
    expect(editor.form.pages.map((item) => item.id)).toEqual(["p1", "p2", "p3"]);
    expect(editor.form.fields.map((item) => [item.id, item.role_id])).toEqual([
      ["a", "r1"],
      ["b", "r1"]
    ]);
    editor.undo();
    expect(editor.form).toBe(before);
  });

  it("go to the signers that their tags name, who are added once", () => {
    const editor = createEditor(form([], { roles: [{ id: "r1", name: "Client" }] }));
    const found = ["a", "b", "c", "d"].map((id) => field(id, "text", { role_id: "" }));
    editor.run(addPages([page], found, { a: "client", b: "Owner", c: "3", d: "owner" }));
    const [client, owner, third] = editor.form.roles;
    expect(editor.form.roles.map((role) => role.name).slice(0, 2)).toEqual(["Client", "Owner"]);
    expect(editor.form.fields.map((item) => item.role_id)).toEqual([client.id, owner.id, third.id, owner.id]);
    editor.undo();
    expect(editor.form.roles).toHaveLength(1);
  });

  it("give their nameless signer a name", () => {
    const editor = createEditor(form([], { roles: [{ id: "x", name: "" }] }));
    expect(editor.form.roles[0].id).toBe("x");
    expect(editor.form.roles[0].name).not.toBe("");
  });
});
