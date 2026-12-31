// The numbers of /v1/stats and the feed of /v1/events.

import { apiGet } from "@/services/api";
import type { InkStep } from "@/ui/ink";

export interface Stats {
  total_submissions: number;
  pending_submissions: number;
  in_progress_submissions: number;
  completed_submissions: number;
  total_templates: number;
  total_submitters: number;
}

export interface FeedItem {
  /** "<document id>:<number in its journal>" */
  id: string;
  type: string;
  /** English text of the server, for a type that the application does not know */
  message: string;
  document_name?: string;
  signer_name?: string;
  created_at: string;
  ip?: string;
  location?: string;
  reason?: string;
}

export interface FeedPage {
  items: FeedItem[];
  next_cursor: string;
}

const FEED_PART = 20;

export const fetchStats = async (): Promise<Stats> => (await apiGet<Stats>("/stats")).data;

export async function fetchEvents(cursor = ""): Promise<FeedPage> {
  const query = new URLSearchParams({ limit: String(FEED_PART), ...(cursor && { cursor }) });
  return (await apiGet<FeedPage>(`/events?${query}`)).data;
}

export interface Shares {
  signed: number;
  working: number;
  unopened: number;
  /** Declined, expired or revoked */
  closed: number;
}

/** What has become of the documents that were sent. */
export function shares(stats: Stats): Shares {
  const {
    total_submissions: total,
    completed_submissions: signed,
    in_progress_submissions: working,
    pending_submissions: unopened
  } = stats;
  return { signed, working, unopened, closed: total - signed - working - unopened };
}

const CELLS = 16;

/**
 * One ink line over all documents, in cells of the same width: every state gets cells by its share,
 * and at least one if it has any document.
 */
export function lineSteps({ signed, working, unopened, closed }: Shares): InkStep[] {
  const parts = [
    ["done", signed],
    ["open", working],
    ["waiting", unopened],
    ["declined", closed]
  ] as const;
  const total = signed + working + unopened + closed;
  if (!total) {
    return [];
  }
  const cells = parts.map(([, count]) => (count ? Math.max(1, Math.round((count / total) * CELLS)) : 0));
  // The largest part gives or takes what rounding has left
  cells[cells.indexOf(Math.max(...cells))] += CELLS - cells.reduce((sum, count) => sum + count, 0);
  // The label is only the seed of the loops
  return parts.flatMap(([state], i) => Array.from({ length: cells[i] }, (_, n) => ({ label: `${state}${n}`, state })));
}
