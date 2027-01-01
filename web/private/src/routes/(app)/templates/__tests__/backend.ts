// A server in memory for the tests of this folder. It imports nothing of the application: the
// mock of `@/services/api` loads it while the application is being loaded.

import { SvelteURL } from "svelte/reactivity";
import { vi } from "vitest";
import { address } from "./address.svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

export interface Stored {
  id: string;
  name: string;
  folder_id: string;
  category?: string;
  is_favorite?: boolean;
}

export const server = {
  templates: [] as Stored[],
  folders: [] as { id: string; name: string }[],
  role: "member",
  /** Requests that change something */
  send: vi.fn(async (_method: string, _path: string, _body?: unknown): Promise<unknown> => ({ data: {} }))
};

export const api = (original: object) => ({
  ...original,
  apiGet: async (path: string) => {
    if (path === "/users/me") {
      return {
        data: { user: {}, organization: { id: "o1", role: server.role }, permissions: permissionsOf(server.role) }
      };
    }
    if (path === "/templates/folders") {
      return { data: { items: [...server.folders], next_cursor: "" } };
    }
    const items = server.templates.map((item) => ({ ...item }));
    return { data: { items, next_cursor: "" } };
  },
  apiPost: (path: string, body?: unknown) => server.send("POST", path, body),
  apiPut: (path: string, body?: unknown) => server.send("PUT", path, body),
  apiDelete: (path: string) => server.send("DELETE", path)
});

export const navigation = {
  goto: async (href: string) => {
    address.url = new SvelteURL(href, address.url);
  }
};
