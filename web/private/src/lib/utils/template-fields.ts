type Area = { attachment_id: string };

/**
 * Returns the element of `fields` with the same id, otherwise `field` itself.
 * `$state` arrays store proxies, so a raw (or replaced) object is not found by `indexOf`.
 */
export function findField<T extends { id: string }>(fields: T[], field: T): T {
  return fields.find((f) => f.id === field.id) ?? field;
}

/**
 * Repairs templates saved with repeated ids: one field per id, at the place of the first,
 * taking the variant with the most areas. Fields without id are left as they are.
 */
export function dedupeFields<T extends { id: string; areas?: unknown[] }>(fields: T[]): T[] {
  // a Map keeps the order of first insertion, so a better variant takes the place of the first one
  const unique = new Map<string | T, T>();
  for (const field of fields) {
    const key = field.id || field;
    const kept = unique.get(key);
    if (!kept || (field.areas?.length ?? 0) > (kept.areas?.length ?? 0)) {
      unique.set(key, field);
    }
  }
  return [...unique.values()];
}

/** Removes the document from the schema together with its areas. Does nothing unless confirmed. */
export function removeDocument(
  template: { schema?: Area[]; fields?: { areas?: Area[] }[] },
  item: Area,
  confirmed: boolean
): boolean {
  if (!confirmed) {
    return false;
  }
  template.schema = template.schema?.filter((s) => s.attachment_id !== item.attachment_id);
  for (const field of template.fields ?? []) {
    if (field.areas) {
      field.areas = field.areas.filter((a) => a.attachment_id !== item.attachment_id);
    }
  }
  return true;
}

/** Returns `areas` without those of the option. Areas without an option_id always stay. */
export function removeOptionAreas<T extends { option_id?: string }>(
  areas: T[] = [],
  optionId: string | undefined
): T[] {
  return areas.filter((a) => !a.option_id || a.option_id !== optionId);
}
