import { SvelteSet } from "svelte/reactivity";
import { apiDelete } from "@/services/api";
import { deferred } from "@/ui/toast.svelte";

/**
 * Removed members and revoked invitations, which are not to be shown. The server learns of a
 * removal only after the time to undo it, so a list loaded before that still has the row. This
 * lives as long as the tab, also when the screen is left and opened again.
 */
const removed = new SvelteSet<string>();

export const isRemoved = (id: string): boolean => removed.has(id);

/** Hides the row at once and deletes it on the server later, unless the user takes it back. */
export function removeLater(id: string, endpoint: string, message: string): void {
  deferred({
    message,
    apply: () => removed.add(id),
    revert: () => removed.delete(id),
    commit: (init) => apiDelete(endpoint, init)
  });
}
