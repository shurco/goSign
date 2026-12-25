import { apiGet } from "@/services/api";
import type { Template, TemplateFolder } from "@/models";

interface TemplatePage {
  items: Template[];
  /** The limit that the server has used. It may be lower than the one asked for. */
  limit: number;
}

const MAX_RESTARTS = 3;

/**
 * Loads all templates of the organization, page by page.
 * ponytail: every template is in the memory of the browser, because folders, search and order work
 * there. Filter by folder on the server when an organization has thousands of them.
 */
export async function loadTemplates(): Promise<Template[]> {
  // By id: the last template of a page is also the first of the next one.
  const found = new Map<string, Template>();
  let offset = 0;
  let last: string | undefined;
  let restarts = 0;
  for (;;) {
    const { data } = await apiGet<TemplatePage>(
      `/templates?sort_by=created_at&sort_order=asc&limit=100&offset=${offset}`
    );
    // A template before this page was deleted meanwhile, so the ones after it have moved to the
    // front and some of them are on no page. The last run takes what it gets.
    if (last !== undefined && data.items[0]?.id !== last && restarts < MAX_RESTARTS) {
      restarts++;
      found.clear();
      offset = 0;
      last = undefined;
      continue;
    }
    data.items.forEach((template) => found.set(template.id, template));
    if (data.items.length < data.limit) {
      return [...found.values()];
    }
    last = data.items.at(-1)!.id;
    offset += Math.max(data.limit - 1, 1);
  }
}

/** Loads the folders of the organization, null if there are none. */
export async function loadFolders(): Promise<TemplateFolder[]> {
  const { data } = await apiGet<TemplateFolder[] | null>("/templates/folders");
  return data ?? [];
}
