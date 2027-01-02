// Fields on the clipboard of the browser, to paste them on another page or in another template of
// the same organization.
import { newField } from "./commands/factory";
import { FIELD_TYPES, type Field } from "./form";

const MARK = "firmisto-fields";

export function writeFields(organization: string, fields: readonly Field[]): string {
  return JSON.stringify({ [MARK]: organization, fields });
}

/** The fields of a text of writeFields() for this organization, none for any other text. */
export function readFields(organization: string, text: string): Field[] {
  try {
    const data = JSON.parse(text);
    if (data?.[MARK] !== organization || !Array.isArray(data.fields)) {
      return [];
    }
    return (data.fields as Field[])
      .filter((field) => FIELD_TYPES.includes(field.type) && Array.isArray(field.places))
      .map((field) => ({ ...newField(field.type, field.role_id, field.id), ...field }));
  } catch {
    return [];
  }
}
