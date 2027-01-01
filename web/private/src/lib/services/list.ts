import { apiGet } from "@/services/api";

/** The data of a list of the API: one part of it, and the cursor of the next one. */
export interface ListPart<T = unknown> {
  items: T[];
  /** Empty at the end of the list */
  next_cursor: string;
}

/** Every item of a list, part after part. What else the data has is that of the last answer. */
export async function loadAll<D extends ListPart>(path: string): Promise<D> {
  let { data } = await apiGet<D>(path);
  const items = [...data.items];
  while (data.next_cursor) {
    const query = new URLSearchParams({ cursor: data.next_cursor });
    data = (await apiGet<D>(`${path}${path.includes("?") ? "&" : "?"}${query}`)).data;
    items.push(...data.items);
  }
  return { ...data, items };
}
