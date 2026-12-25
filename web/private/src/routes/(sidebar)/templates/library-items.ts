import type { Template, TemplateFolder } from "@/models";

// Type for unified list item
export interface LibraryItem {
  id: string;
  type: "parent" | "folder" | "template";
  folderName?: string;
  data?: TemplateFolder | Template;
}

interface LibraryView {
  templates: Template[];
  folders: TemplateFolder[];
  /** Null is the root. */
  folderId: string | null;
  query: string;
  category: string;
  sortBy: string;
}

/** The rows of the library: the way back, folders and templates that match the filters, sorted. */
export function buildLibraryItems({
  templates,
  folders,
  folderId,
  query,
  category,
  sortBy
}: LibraryView): LibraryItem[] {
  const items: LibraryItem[] = [];

  // Add parent navigation item (..) when inside a folder
  if (folderId !== null) {
    const currentFolder = folders.find((f) => f.id === folderId);
    items.push({
      id: "parent-navigation",
      type: "parent",
      folderName: currentFolder?.name
    });
  }

  // Add folders first - show all folders at root level (no parent) when no folder selected
  if (folderId === null) {
    folders
      .filter((folder) => !folder.parent_id)
      .forEach((folder) => {
        // Search filter for folders
        if (!query || folder.name.toLowerCase().includes(query.toLowerCase())) {
          items.push({ id: `folder-${folder.id}`, type: "folder", data: folder });
        }
      });
  }

  // Add templates
  let filtered = Array.isArray(templates) ? [...templates] : [];

  // Folder filter
  if (folderId !== null) {
    // Show templates in selected folder
    filtered = filtered.filter((template) => {
      const templateFolderId = template.folder_id || null;
      return String(templateFolderId) === String(folderId);
    });
  } else {
    // Show templates in root (no folder)
    filtered = filtered.filter((template) => {
      const templateFolderId = template.folder_id;
      return !templateFolderId || templateFolderId === null || templateFolderId === "";
    });
  }

  // Search filter
  if (query) {
    const lowerQuery = query.toLowerCase();
    filtered = filtered.filter((template) => template.name.toLowerCase().includes(lowerQuery));
  }

  // Category filter
  if (category) {
    filtered = filtered.filter((template) => template.category === category);
  }

  // Add templates to items
  filtered.forEach((template) => {
    items.push({ id: `template-${template.id}`, type: "template", data: template });
  });

  // Sort - parent navigation always first, then folders, then templates
  items.sort((a, b) => {
    // Parent navigation always comes first
    if (a.type === "parent") {
      return -1;
    }
    if (b.type === "parent") {
      return 1;
    }

    // Folders always come before templates
    if (a.type === "folder" && b.type === "template") {
      return -1;
    }
    if (a.type === "template" && b.type === "folder") {
      return 1;
    }

    // Both are folders - sort by name
    if (a.type === "folder" && b.type === "folder") {
      return (a.data as TemplateFolder).name.localeCompare((b.data as TemplateFolder).name);
    }

    // Both are templates - sort by selected criteria
    if (a.type === "template" && b.type === "template") {
      const at = a.data as Template;
      const bt = b.data as Template;
      switch (sortBy) {
        case "name":
          return at.name.localeCompare(bt.name);
        case "created_at":
          return new Date(bt.created_at).getTime() - new Date(at.created_at).getTime();
        case "usage":
          return (
            ((bt as any).submitter_count ?? bt.submitters?.length ?? 0) -
            ((at as any).submitter_count ?? at.submitters?.length ?? 0)
          );
        default:
          return 0;
      }
    }

    return 0;
  });

  return items;
}
