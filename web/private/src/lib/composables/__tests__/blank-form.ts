import type { Field } from "@/models/template";

/** A form with three fields without conditions, and no answers. */
export function blankForm(): { fields: Field[]; formData: Record<string, any> } {
  const field = (id: string, name: string, type: Field["type"]): Field => ({
    id,
    type,
    name,
    submitter_id: "",
    required: false
  });
  return {
    fields: [
      field("field_1", "Field 1", "text"),
      field("field_2", "Field 2", "number"),
      field("field_3", "Field 3", "text")
    ],
    formData: { field_1: "", field_2: 0, field_3: "" }
  };
}
