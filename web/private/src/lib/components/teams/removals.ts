import { SvelteSet } from "svelte/reactivity";
import { apiDelete } from "@/services/api";
import { deferred } from "@/ui/toast.svelte";

/**
 * Removed rows (members, invitations, webhooks, API keys), which are not to be shown. The server
 * learns of a removal only after the time to undo it or when the tab is hidden, so a list loaded
 * before that still has the row. This lives as long as the tab, also when the screen is left and
 * opened again.
 */
const removed = new SvelteSet<string>();

export const isRemoved = (id: string): boolean => removed.has(id);

let reload: (() => Promise<unknown>) | undefined;

/**
 * The open screen says how to load its lists again after a removal that the server has not done.
 * @returns forgets it
 */
export function onFailedRemoval(load: () => Promise<unknown>): () => void {
  reload = load;
  return () => (reload = undefined);
}

/**
 * Hides the row at once and deletes it on the server later, unless the user takes it back. A
 * hidden tab may sleep or be discarded while access stays, so then it is deleted at once.
 */
export function removeLater(id: string, endpoint: string, message: string): void {
  deferred({
    message,
    apply: () => removed.add(id),
    revert: () => removed.delete(id),
    sendOnHide: true,
    commit: async (init) => {
      try {
        await apiDelete(endpoint, init);
      } catch (error) {
        // Before the row is shown again: somebody else may have removed it, or it may be a member now
        await reload?.().catch((reason) => console.error("Failed to load the lists:", reason));
        throw error;
      }
    }
  });
}
