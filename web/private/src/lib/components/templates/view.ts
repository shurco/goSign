// What the templates screen shows: its state in the address, the categories, filters and order.

import { getLocale, t } from "@/i18n/index.svelte";
import type { Template, TemplateFolder } from "@/models";
import type { InkStep } from "@/ui/ink";

const CATEGORIES = [
  { value: "business", tone: "yellow" },
  { value: "legal", tone: "lilac" },
  { value: "personal", tone: "mint" },
  { value: "education", tone: "ink" }
] as const;

const SORTS = ["name", "new", "used"] as const;
export type Sort = (typeof SORTS)[number];

export interface View {
  /** Empty is the root */
  folder: string;
  category: string;
  sort: Sort;
  q: string;
  /** The template whose row is open */
  open: string;
}

const known = (category = "") => CATEGORIES.find((item) => item.value === category.toLowerCase());

export const toneOf = (category?: string) => known(category)?.tone ?? "plain";

/** A category that the list does not know is shown as it is */
export function categoryName(category?: string): string {
  const found = known(category);
  return found ? t(`templates.${found.value}`) : category || t("library.noCategory");
}

export const categoryOptions = () => CATEGORIES.map(({ value }) => ({ value, label: t(`templates.${value}`) }));

export function readView(params: Pick<URLSearchParams, "get">): View {
  return {
    folder: params.get("folder") ?? "",
    category: known(params.get("category") ?? "")?.value ?? "",
    sort: SORTS.find((sort) => sort === params.get("sort")) ?? "name",
    q: params.get("q") ?? "",
    open: params.get("open") ?? ""
  };
}

/** The address of a view, without what is as usual */
export function viewHref(view: Partial<View>): string {
  const query = Object.entries(view)
    .filter(([key, value]) => value && !(key === "sort" && value === "name"))
    .map(([key, value]) => `${key}=${encodeURIComponent(value)}`)
    .join("&");
  return query ? `/templates?${query}` : "/templates";
}

/** The folder of a template, the root if that folder is not there */
export function folderOf(template: Template, folders: readonly TemplateFolder[]): string {
  return folders.some((folder) => folder.id === template.folder_id) ? template.folder_id : "";
}

export const matchesName = (name: string, q: string): boolean => name.toLowerCase().includes(q.toLowerCase());

/**
 * The templates of a view. A search looks through every folder. The open one stays also when a new
 * name, category or folder no longer matches: it would leave from under the hands of the user.
 */
export function listTemplates(
  templates: readonly Template[],
  folders: readonly TemplateFolder[],
  view: View
): Template[] {
  const byName = (a: Template, b: Template) => a.name.localeCompare(b.name, getLocale());
  const orders: Record<Sort, (a: Template, b: Template) => number> = {
    name: byName,
    new: (a, b) => Date.parse(b.created_at) - Date.parse(a.created_at),
    used: (a, b) => (b.usage_count ?? 0) - (a.usage_count ?? 0) || byName(a, b)
  };
  return templates
    .filter(
      (template) =>
        template.id === view.open ||
        ((view.q ? matchesName(template.name, view.q) : folderOf(template, folders) === view.folder) &&
          (!view.category || known(template.category)?.value === view.category))
    )
    .sort(orders[view.sort]);
}

/** The favorite that was sent most often */
export function featuredTemplate(templates: readonly Template[]): Template | undefined {
  return templates
    .filter((template) => template.is_favorite)
    .sort((a, b) => (b.usage_count ?? 0) - (a.usage_count ?? 0))[0];
}

/** The line of a template: nobody has signed. The count stands next to it in words. */
export function signerSteps(count = 0): InkStep[] {
  // Above seven the line writes its own count of signatures, which a template does not have
  return Array.from({ length: Math.min(count, 7) }, () => ({ label: "", state: "waiting" }));
}
