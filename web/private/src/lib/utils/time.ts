import { getLocale } from "@/i18n/index.svelte";

/** Format an ISO date in the way of the browser, an empty string if there is none */
export const formatDate = (date?: string): string => (date ? new Date(date).toLocaleDateString() : "");

/** Format a date (ISO string or Date) using pattern: DD, MM, YYYY, MMM, etc. */
export function formatDateByPattern(dateInput: string | Date, format: string): string {
  const date = typeof dateInput === "string" ? new Date(dateInput) : dateInput;
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  const monthFormats: Record<string, "numeric" | "2-digit" | "short" | "long"> = {
    M: "numeric",
    MM: "2-digit",
    MMM: "short",
    MMMM: "long"
  };
  const dayFormats: Record<string, "numeric" | "2-digit"> = {
    D: "numeric",
    DD: "2-digit"
  };
  const yearFormats: Record<string, "numeric" | "2-digit"> = {
    YYYY: "numeric",
    YY: "2-digit"
  };
  const dayMatch = format.match(/D+/);
  const monthMatch = format.match(/M+/);
  const yearMatch = format.match(/Y+/);
  const parts = new Intl.DateTimeFormat([], {
    day: dayMatch ? dayFormats[dayMatch[0]] || "numeric" : "numeric",
    month: monthMatch ? monthFormats[monthMatch[0]] || "numeric" : "numeric",
    year: yearMatch ? yearFormats[yearMatch[0]] || "numeric" : "numeric"
  }).formatToParts(date);
  const dayPart = parts.find((p) => p.type === "day");
  const monthPart = parts.find((p) => p.type === "month");
  const yearPart = parts.find((p) => p.type === "year");
  return format
    .replace(/D+/, dayPart?.value ?? "")
    .replace(/M+/, monthPart?.value ?? "")
    .replace(/Y+/, yearPart?.value ?? "");
}

/** "today", "tomorrow", "yesterday" or the date, by the days of the time zone of the browser. */
export function formatDay(value: string, now = new Date()): string {
  const date = new Date(value);
  const midnight = (day: Date) => new Date(day.getFullYear(), day.getMonth(), day.getDate()).getTime();
  const days = Math.round((midnight(date) - midnight(now)) / 86_400_000); // a day with a clock change is not 24 h
  if (Math.abs(days) <= 1) {
    return new Intl.RelativeTimeFormat(getLocale(), { numeric: "auto" }).format(days, "day");
  }
  return new Intl.DateTimeFormat(getLocale(), {
    day: "numeric",
    month: "short",
    year: date.getFullYear() === now.getFullYear() ? undefined : "numeric"
  }).format(date);
}

/** formatDay with the time and the time zone. */
export function formatMoment(value: string, now = new Date()): string {
  const time = new Intl.DateTimeFormat(getLocale(), { hour: "numeric", minute: "2-digit", timeZoneName: "short" });
  return `${formatDay(value, now)}, ${time.format(new Date(value))}`;
}
