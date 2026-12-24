import { describe, expect, it } from "vitest";
import { dedupeFields, findField, removeDocument, removeOptionAreas } from "../template-fields";

type Field = { id: string; name?: string; areas?: { attachment_id: string; page: number }[] };

const area = (attachment_id: string, page = 0) => ({ attachment_id, page });

describe("findField", () => {
  it("returns the stored proxy for the raw object that was pushed into state", () => {
    const fields = $state<Field[]>([]);
    const raw: Field = { id: "a", areas: [] };
    fields.push(raw);

    // the cause of the duplicate: state holds a proxy, not the raw object
    expect(fields.indexOf(raw)).toBe(-1);
    expect(fields.indexOf(findField(fields, raw))).toBe(0);
  });

  it("returns the current element for an object held from before the fields were replaced", () => {
    const template = $state<{ fields: Field[] }>({ fields: [{ id: "a", areas: [] }] });
    const stale = template.fields[0];
    template.fields = JSON.parse(JSON.stringify(template.fields));

    expect(template.fields.indexOf(findField(template.fields, stale))).toBe(0);
  });

  it("returns the field itself when its id is not in the array", () => {
    const field: Field = { id: "b" };

    expect(findField([{ id: "a" }], field)).toBe(field);
  });
});

describe("dedupeFields", () => {
  it("keeps the variant with coordinates out of two with one id", () => {
    const fields: Field[] = [
      { id: "a", areas: [] },
      { id: "a", areas: [area("doc")] }
    ];

    expect(dedupeFields(fields)).toEqual([{ id: "a", areas: [area("doc")] }]);
  });

  it("keeps the variant with the most areas at the place of the first one", () => {
    const fields: Field[] = [
      { id: "a" },
      { id: "b", areas: [] },
      { id: "a", areas: [area("doc"), area("doc", 1)] },
      { id: "a", areas: [area("doc")] }
    ];

    expect(dedupeFields(fields)).toEqual([
      { id: "a", areas: [area("doc"), area("doc", 1)] },
      { id: "b", areas: [] }
    ]);
  });

  it("leaves fields without id untouched", () => {
    const fields = [
      { id: "", name: "one" },
      { id: "", name: "two" }
    ];

    expect(dedupeFields(fields)).toEqual(fields);
  });
});

describe("removeDocument", () => {
  const makeTemplate = () => ({
    schema: [{ attachment_id: "doc1" }, { attachment_id: "doc2" }],
    fields: [{ id: "a", areas: [area("doc1"), area("doc2"), area("doc1", 1)] }, { id: "b" }]
  });

  it("changes nothing when the removal is not confirmed", () => {
    const template = $state(makeTemplate());

    expect(removeDocument(template, template.schema[0], false)).toBe(false);
    expect($state.snapshot(template)).toEqual(makeTemplate());
  });

  it("removes the document and only its areas when confirmed", () => {
    const template = $state(makeTemplate());

    expect(removeDocument(template, template.schema[0], true)).toBe(true);
    expect($state.snapshot(template)).toEqual({
      schema: [{ attachment_id: "doc2" }],
      fields: [{ id: "a", areas: [area("doc2")] }, { id: "b" }]
    });
  });
});

describe("removeOptionAreas", () => {
  const areas = [
    { option_id: "one", page: 0 },
    { page: 1 },
    { option_id: "two", page: 2 },
    { option_id: "one", page: 3 }
  ];

  it("removes nothing when the option has no area", () => {
    expect(removeOptionAreas(areas, "three")).toEqual(areas);
  });

  it("removes the only area of the option", () => {
    expect(removeOptionAreas(areas, "two")).toEqual([areas[0], areas[1], areas[3]]);
  });

  it("removes both areas of the option and keeps areas without option_id", () => {
    expect(removeOptionAreas(areas, "one")).toEqual([areas[1], areas[2]]);
  });

  it("keeps areas without option_id when the option has no id", () => {
    expect(removeOptionAreas(areas, undefined)).toEqual(areas);
  });

  // The server omits an empty list, so a loaded field may have no `areas` at all.
  it("accepts a field without areas", () => {
    expect(removeOptionAreas(undefined, "one")).toEqual([]);
  });
});
