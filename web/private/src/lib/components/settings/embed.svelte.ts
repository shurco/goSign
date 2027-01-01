// The sites that may show the signing pages of the organization in a frame. The list lives here and
// not in the page: a removal waits for "Undo", also after the page is left.
import { SvelteSet } from "svelte/reactivity";
import { apiGet, apiPut } from "@/services/api";
import { deferred, flush } from "@/ui/toast.svelte";

const PATH = "/settings/embed";
/** As on the server, internal/handlers/api/embed.go */
export const MAX_ORIGINS = 20;

interface EmbedSettings {
  origins: string[];
}

let stored = $state.raw<string[]>([]);
/** Taken off the screen, not yet off the server */
const removed = new SvelteSet<string>();

export const shownOrigins = (): string[] => stored.filter((origin) => !removed.has(origin));

export async function loadOrigins(): Promise<void> {
  stored = (await apiGet<EmbedSettings>(PATH)).data.origins;
}

/** The server takes the whole list and answers with the form it stores */
async function save(origins: string[], init?: RequestInit): Promise<void> {
  stored = (await apiPut<EmbedSettings>(PATH, { origins }, init)).data.origins;
}

export async function addOrigin(address: string): Promise<void> {
  await flush(); // a waiting removal goes first, "Undo" must not bring back what this save drops
  await save([...shownOrigins(), address]);
}

export function removeOrigin(address: string, message: string): void {
  deferred({
    message,
    apply: () => removed.add(address),
    revert: () => removed.delete(address),
    sendOnHide: true,
    commit: async (init) => {
      await save(shownOrigins(), init);
      removed.delete(address);
    }
  });
}

/** Why the server has refused an address, for the text under the field. The server decides. */
export function addressProblem(address: string): "mask" | "https" | "path" | "address" {
  const [, scheme, rest = ""] = /^(https?):\/\/(.*)$/i.exec(address) ?? [];
  if (scheme?.toLowerCase() === "http" && !/^localhost([:/?#]|$)/i.test(rest)) {
    return "https";
  }
  if (/[/?#]/.test(rest)) {
    return "path";
  }
  return address.includes("*") ? "mask" : "address";
}
