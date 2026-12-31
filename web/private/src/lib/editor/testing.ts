// Forms for the tests of the editor.
import { newField } from "./commands/factory";
import type { Field, FieldType, Form, Place } from "./form";

export const place = (patch: Partial<Place> = {}): Place => ({
  page_id: "p1",
  x: 0.1,
  y: 0.1,
  w: 0.2,
  h: 0.05,
  ...patch
});

export function field(id: string, type: FieldType = "text", patch: Partial<Field> = {}): Field {
  return { ...newField(type, "r1", id), places: [place()], ...patch };
}

export function form(fields: Field[] = [], patch: Partial<Form> = {}): Form {
  return {
    version: 1,
    title: "Lease",
    locale: "en",
    timezone: "UTC",
    roles: [
      { id: "r1", name: "Tenant" },
      { id: "r2", name: "Owner" }
    ],
    pages: ["p1", "p2"].map((id) => ({ id, file_id: `file-${id}`, name: id, sha256: "ab" })),
    fields,
    ...patch
  };
}
