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
