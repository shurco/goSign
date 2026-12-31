// The templates and folders of the organization and what can be done with them.

import { SvelteSet } from "svelte/reactivity";
import { t } from "@/i18n/index.svelte";
import type { Template, TemplateFolder } from "@/models";
import { apiDelete, apiPost, apiPut, loadErrorText } from "@/services/api";
import { loadFolders, loadTemplates } from "@/services/templates";
import { deferred, toastError } from "@/ui/toast.svelte";

// What is deleted or waits for it. It lives outside of the screen: a list that is loaded while the
// countdown runs, also after leaving the screen and coming back, still has the row.
const deleted = new SvelteSet<string>();

function deleteLater(id: string, path: string, message: string, reload: () => unknown): void {
  deferred({
    message,
    apply: () => deleted.add(id),
    revert: () => deleted.delete(id),
    commit: async (init) => {
      try {
        await apiDelete(path, init);
      } catch (error) {
        void reload(); // somebody else may have deleted it
        throw error;
      }
    }
  });
}

export function createLibrary() {
  let allTemplates = $state<Template[]>([]);
  let allFolders = $state<TemplateFolder[]>([]);
  let loaded = $state(false);
  let loadError = $state("");
  let copying = $state(false);
  const templates = $derived(allTemplates.filter((template) => !deleted.has(template.id)));
  const folders = $derived(allFolders.filter((folder) => !deleted.has(folder.id)));

  // Also while another load is running: that one may have started before a change, so only the
  // last one counts.
  let lastLoad = 0;
  async function load(): Promise<void> {
    const run = ++lastLoad;
    try {
      const [nextFolders, nextTemplates] = await Promise.all([loadFolders(), loadTemplates()]);
      if (run === lastLoad) {
        allFolders = nextFolders;
        allTemplates = nextTemplates;
        loaded = true;
        loadError = "";
      }
    } catch (error) {
      console.error("Failed to load the template library:", error);
      if (run === lastLoad) {
        loadError = loadErrorText(error);
      }
    }
  }

  /** Sends a change and loads the library again. False, with the reason told, if it has failed. */
  async function send(request: () => Promise<unknown>): Promise<boolean> {
    try {
      await request();
    } catch (error) {
      console.error("Failed to change the template library:", error);
      toastError(error);
      return false;
    }
    await load();
    return true;
  }

  /** Shows the change at once and takes it back if the server refuses it */
  async function change(template: Template, patch: Partial<Template>, request: () => Promise<unknown>) {
    const before = Object.fromEntries(Object.keys(patch).map((key) => [key, template[key as keyof Template]]));
    Object.assign(template, patch);
    if (!(await send(request))) {
      Object.assign(template, before);
    }
  }

  return {
    get templates() {
      return templates;
    },
    get folders() {
      return folders;
    },
    get loaded() {
      return loaded;
    },
    get loadError() {
      return loadError;
    },
    /** A copy is being made: a second press would make another one */
    get copying() {
      return copying;
    },
    load,
    rename: (template: Template, name: string) =>
      change(template, { name }, () => apiPut(`/templates/${template.id}`, { name })),
    setCategory: (template: Template, category: string) =>
      change(template, { category }, () => apiPut(`/templates/${template.id}`, { category: category || null })),
    move: (template: Template, folderId: string) =>
      change(template, { folder_id: folderId }, () =>
        apiPut(`/templates/${template.id}/move`, { folder_id: folderId })
      ),
    toggleFavorite: (template: Template) => {
      const favorite = !template.is_favorite;
      return change(template, { is_favorite: favorite }, () =>
        favorite
          ? apiPost("/templates/favorites", { template_id: template.id })
          : apiDelete(`/templates/favorites/${template.id}`)
      );
    },
    /** The id of the copy, nothing if there is none */
    async copy(template: Template): Promise<string | undefined> {
      if (copying) {
        return;
      }
      copying = true;
      // The server takes a name of up to 255 characters, with the word that marks the copy
      const name = t("templates.copyName", { name: [...template.name].slice(0, 230).join("") });
      let id: string | undefined;
      await send(async () => {
        id = (await apiPost<{ id: string }>(`/templates/${template.id}/copy`, { name })).data.id;
      });
      copying = false;
      return id;
    },
    createFolder: (name: string) => send(() => apiPost("/templates/folders", { name })),
    renameFolder: (folder: TemplateFolder, name: string) =>
      send(() => apiPut(`/templates/folders/${folder.id}`, { name })),
    remove: (template: Template) =>
      deleteLater(
        template.id,
        `/templates/${template.id}`,
        t("library.templateDeleted", { name: template.name }),
        load
      ),
    removeFolder: (folder: TemplateFolder) =>
      deleteLater(folder.id, `/templates/folders/${folder.id}`, t("library.folderDeleted", { name: folder.name }), load)
  };
}

export type Library = ReturnType<typeof createLibrary>;
