/** The webhooks and their deliveries, as the screens of the section show them. */
import { getLocale, t } from "@/i18n/index.svelte";
import { apiGet } from "@/services/api";
import type { ListPart } from "@/services/list";
import { formatDay } from "@/utils/time";
import { eventName } from "./WebhookForm.svelte";

export interface Webhook {
  id: string;
  url: string;
  events: string[];
  enabled: boolean;
  secret_set: boolean;
  /** Set if the server has switched it off */
  disabled_reason?: "gone" | "failing" | "";
  last_triggered_at?: string;
}

export interface Delivery {
  id: string;
  event_type: string;
  event_id: string;
  document_id?: string;
  state: "pending" | "delivered" | "failed";
  /** In this round */
  tries: number;
  /** The log has a try, of this round or of one before */
  tried: boolean;
  /** Code of the last answer, 0 without one */
  status: number;
  created_at: string;
  next_attempt_at?: string;
}

export interface Attempt {
  at: string;
  status?: number;
  error?: string;
  response?: string;
  response_not_kept?: boolean;
}

export interface FullDelivery {
  id: string;
  event_id: string;
  payload: string;
  state: Delivery["state"];
  tries: number;
  attempts: Attempt[] | null;
  next_attempt_at?: string;
}

/** Tries of one round, see internal/webhooks */
export const MAX_TRIES = 10;

export async function loadDeliveries(
  webhookId: string,
  query: { limit?: number; cursor?: string } = {}
): Promise<ListPart<Delivery>> {
  const search = new URLSearchParams();
  if (query.limit) search.set("limit", String(query.limit));
  if (query.cursor) search.set("cursor", query.cursor);
  return (await apiGet<ListPart<Delivery>>(`/settings/webhooks/${webhookId}/deliveries?${search}`)).data;
}

export async function loadDelivery(webhookId: string, id: string): Promise<FullDelivery> {
  return (await apiGet<FullDelivery>(`/settings/webhooks/${webhookId}/deliveries/${id}`)).data;
}

/** Waits for a try after the one at `last`. Null if the queue has not got to it in a quarter of a minute. */
export async function waitForTry(webhookId: string, id: string, last?: string): Promise<FullDelivery | null> {
  for (const delay of [500, 1000, 2000, 4000, 8000]) {
    await new Promise((resolve) => setTimeout(resolve, delay));
    const delivery = await loadDelivery(webhookId, id);
    // A send by hand adds a try to the log and may change nothing else
    if (delivery.attempts?.at(-1)?.at !== last) {
      return delivery;
    }
  }
  return null;
}

export const disabledText = (reason: Webhook["disabled_reason"]): string =>
  t(reason === "gone" ? "webhookLog.offGone" : "webhookLog.offFailing");

export const deliveryEvent = (type: string): string => (type === "ping" ? t("webhookLog.ping") : eventName(type));

export function stateText({ state, tries }: Pick<Delivery, "state" | "tries">): string {
  if (state === "delivered") {
    return t("webhookLog.delivered");
  }
  if (state === "pending" && !tries) {
    return t("webhookLog.queued");
  }
  return t(state === "pending" ? "webhookLog.retrying" : "webhookLog.failed", { tries, max: MAX_TRIES });
}

export const codeText = (status: number | undefined): string | number => status || t("webhookLog.noAnswer");

const clock = (value: string): string =>
  new Intl.DateTimeFormat(getLocale(), { hour: "2-digit", minute: "2-digit" }).format(new Date(value));

const isToday = (value: string): boolean => new Date(value).toDateString() === new Date().toDateString();

/** The time of today, the day of any other. */
export const shortWhen = (value: string): string => (isToday(value) ? clock(value) : formatDay(value));

/** The time, after the day if that is not today. */
export const moment = (value: string): string =>
  isToday(value) ? clock(value) : `${formatDay(value)}, ${clock(value)}`;
