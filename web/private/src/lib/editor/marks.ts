// What the list of fields says about a field besides its name.
import { t } from "@/i18n/index.svelte";
import type { Field } from "./form";

export function marksOf(field: Field, repeated: ReadonlySet<string>): string[] {
  return [
    field.places.length ? "" : t("layout.mark.noPlace"),
    repeated.has(field.id) ? t("layout.mark.sameName") : "",
    field.rules.length ? t("layout.mark.conditions") : "",
    field.required ? "" : t("layout.mark.optional")
  ].filter(Boolean);
}
