import { apiGet } from "@/services/api";
import type { Template, TemplateFolder } from "@/models";

interface TemplatePage {
  items: Template[];
  total: number;
  /** The limit that the server has used. It may be lower than the one asked for. */
  limit: number;
}

/**
 * Loads all templates of the organization, page by page.
 * ponytail: every template is in the memory of the browser, because folders, search and order work
 * there. Filter by folder on the server when an organization has thousands of them.
 */
export async function loadTemplates(): Promise<Template[]> {
  // By id: a template can move to the next page while the pages are loading.
  const found = new Map<string, Template>();
  let offset = 0;
  let total: number;
  do {
    const { data } = await apiGet<TemplatePage>(
      `/templates?sort_by=created_at&sort_order=asc&limit=100&offset=${offset}`
    );
    data.items.forEach((template) => found.set(template.id, template));
    total = data.total;
    offset += data.limit;
  } while (offset < total);
  return [...found.values()];
}

/** Loads the folders of the organization, null if there are none. */
export async function loadFolders(): Promise<TemplateFolder[]> {
  const { data } = await apiGet<TemplateFolder[] | null>("/templates/folders");
  return data ?? [];
}
