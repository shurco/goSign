// The exports of the whole archive, /v1/exports: what they are and what the screen says about them.
import { d, getLocale, t } from "@/i18n/index.svelte";
import { apiGet, ApiError, apiPost } from "@/services/api";
import { errorText } from "@/services/api-errors";

const PATH = "/exports";

/** The states of documents that an export can have, as internal/export.States */
export const STATES = ["completed", "sent", "declined", "expired", "voided", "draft"] as const;

export interface Filter {
  /** Days of creation, YYYY-MM-DD. Empty: no limit. */
  from: string;
  to: string;
  states: string[];
}

export interface Export extends Filter {
  id: string;
  state: "pending" | "running" | "ready" | "failed" | "expired";
  done: number;
  total: number;
  size: number;
  expires_at: string | null;
  /** Of a failed one: storage, file_damaged or failed */
  error: string;
}

export const isBuilding = ({ state }: Export): boolean => state === "pending" || state === "running";

export const buildExport = async ({ from, to, states }: Filter): Promise<void> => {
  await apiPost(PATH, { from, to, states });
};

export const isGone = (error: unknown): boolean => error instanceof ApiError && error.status === 404;

/**
 * Starts the download of an archive: the browser writes it to the disk as it comes. The address holds for a
 * minute, so it is asked for now. False if the archive is not there any more.
 */
export async function downloadExport(id: string): Promise<boolean> {
  const { data } = await apiGet<{ url?: string }>(`${PATH}/${id}`);
  if (!data.url) {
    return false;
  }
  const link = document.createElement("a");
  link.href = data.url;
  link.download = ""; // a refusal is then not shown in place of the page
  link.click();
  return true;
}

/** Why the server does not start an export */
export function refusedText(error: unknown): string {
  const code = error instanceof ApiError ? error.code : undefined;
  if (code === "export_in_progress" || code === "export_limit") {
    return t(`exports.refused.${code}`);
  }
  return errorText(error);
}

/** A day of the filter. Without a time it would be read as UTC, and be the day before west of it. */
const day = (date: string): string => d(`${date}T00:00:00`);

function period({ from, to }: Filter): string {
  if (from && to) {
    return `${day(from)} – ${day(to)}`;
  }
  if (from) {
    return t("exports.since", { date: day(from) });
  }
  return to ? t("exports.until", { date: day(to) }) : t("exports.allTime");
}

/** "1 Jan 2026 – 31 Dec 2026 · Signed by all" */
export function titleOf(item: Filter): string {
  const states =
    item.states.length === STATES.length
      ? t("exports.allDocuments")
      : new Intl.ListFormat(getLocale(), { type: "unit" }).format(
          item.states.map((state) => t(`exports.states.${state}`))
        );
  return `${period(item)} · ${states}`;
}
