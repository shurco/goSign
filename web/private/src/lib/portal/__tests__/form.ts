/** A form for the tests: the defaults of a field, and one signer. */
import type { Field, FieldType, Form } from "@/editor/form";

export function field(id: string, type: FieldType = "text", more: Partial<Field> = {}): Field {
  return {
    id,
    type,
    role_id: "r1",
    name: id,
    translations: {},
    hint: { title: "", text: "" },
    required: true,
    read_only: false,
    default: null,
    options: [],
    check: { kind: "", min: null, max: null, step: null, pattern: "", message: "" },
    look: {
      format: "",
      size: 0,
      color: "",
      style: "",
      align: "",
      methods: ["drawn", "typed", "upload"],
      show_id: false,
      with_logo: false,
      reasons: []
    },
    rules: [],
    places: [{ page_id: "p1", x: 0.1, y: 0.1, w: 0.2, h: 0.05 }],
    ...more
  };
}

export function form(...fields: Field[]): Form {
  return {
    version: 1,
    title: "Agreement",
    locale: "en",
    timezone: "UTC",
    roles: [{ id: "r1", name: "Signer" }],
    pages: [{ id: "p1", file_id: "f1", name: "1", sha256: "" }],
    fields
  };
}
