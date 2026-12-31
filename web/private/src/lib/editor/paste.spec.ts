import { describe, expect, it } from "vitest";
import { readFields, writeFields } from "./clipboard";
import { copiesOf } from "./commands/duplicate";
import type { Rule } from "./form";
import { field, form, place } from "./testing";

const about = (id: string): Rule => ({
  action: "show",
  match: "all",
  when: [{ field_id: id, op: "is_not_empty", value: null }]
});

describe("pasting", () => {
  const source = [
    field("outside"),
    field("a", "text", { name: "City" }),
    field("b", "text", { rules: [about("a"), about("outside")] })
  ];

  it("leads a condition inside of the group to the copy and one outside to its field", () => {
    const [a, b] = copiesOf(form(source), source.slice(1), { pageId: "p1", roleId: "r2" });
    expect(b.rules.map((rule) => rule.when[0].field_id)).toEqual([a.id, "outside"]);
    expect(a.name).toBe("City 2");
    expect(a.places[0].x).toBeGreaterThan(source[1].places[0].x);
  });

  it("gives the fields of an unknown signer to the chosen one, in another template too", () => {
    const other = form([], { roles: [{ id: "x", name: "Other" }] });
    const [a] = copiesOf(other, source.slice(1, 2), { pageId: "p2", roleId: "x" });
    expect(a).toMatchObject({ role_id: "x", name: "City", places: [{ page_id: "p2" }] });
  });

  it("brings no signature into a template without pages", () => {
    const empty = form([], { pages: [] });
    const sources = [field("a", "signature"), field("b")];
    expect(copiesOf(empty, sources, { pageId: "", roleId: "r1" }).map((item) => item.type)).toEqual(["text"]);
  });

  it("makes one place of the same spot on every page", () => {
    const everywhere = field("a", "initials", { places: [place(), place({ page_id: "p2" }), place({ x: 0.6 })] });
    const [copy] = copiesOf(form(), [everywhere], { pageId: "p1", roleId: "r1" });
    expect(copy.places).toHaveLength(2);
  });

  it("reads only fields of the same organization", () => {
    const text = writeFields("org", source);
    expect(readFields("org", text)).toHaveLength(3);
    expect(readFields("another", text)).toEqual([]);
    expect(readFields("org", "plain text")).toEqual([]);
  });
});
