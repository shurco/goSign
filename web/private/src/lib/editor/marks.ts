// What the list of fields says about a field besides its name.
import { t } from "@/i18n/index.svelte";
import type { Field } from "./form";
import { problemsOf } from "./problems";

export function marksOf(field: Field, repeated: ReadonlySet<string>): string[] {
  return [
    ...problemsOf(field).map((problem) => t(`layout.problem.${problem}`)),
    field.places.length || field.type !== "file" ? "" : t("layout.mark.noPlace"),
    repeated.has(field.id) ? t("layout.mark.sameName") : "",
    field.rules.length ? t("layout.mark.conditions") : "",
    field.required ? "" : t("layout.mark.optional")
  ].filter(Boolean);
}
