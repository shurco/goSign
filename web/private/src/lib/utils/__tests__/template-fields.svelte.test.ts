import { describe, expect, it } from "vitest";
import { dedupeFields } from "../template-fields";

type Field = { id: string; name?: string; areas?: { attachment_id: string; page: number }[] };

const area = (attachment_id: string, page = 0) => ({ attachment_id, page });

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
