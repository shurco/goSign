import { loadAll, type ListPart } from "@/services/list";
import type { Template, TemplateFolder } from "@/models";

/**
 * Loads all templates of the organization, page by page. In the order of creation, which no change
 * of a template moves.
 * ponytail: every template is in the memory of the browser, because folders, search and order work
 * there. Filter by folder on the server when an organization has thousands of them.
 */
export async function loadTemplates(): Promise<Template[]> {
  return (await loadAll<ListPart<Template>>("/templates?sort_by=created_at&sort_order=asc&limit=100")).items;
}

/** Loads the folders of the organization, by name in the order of the language of the browser. */
export async function loadFolders(): Promise<TemplateFolder[]> {
  const { items } = await loadAll<ListPart<TemplateFolder>>("/templates/folders");
  return items.sort((a, b) => a.name.localeCompare(b.name));
}
