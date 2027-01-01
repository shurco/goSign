// The days of the automatic reminders as they are typed and as the server takes them.

/** What /v1/settings/documents has: the deadline and the reminders of new documents */
export interface DocumentDefaults {
  /** 0 for no deadline */
  expire_days: number;
  reminder_days: number[];
}

/** "3, 7" as days, each once and in order. Empty text is no reminders, null is what the server refuses. */
export function parseDays(text: string): number[] | null {
  const parts = text.split(/[\s,;]+/).filter(Boolean);
  if (!parts.every((part) => /^\d+$/.test(part))) {
    return null;
  }
  const days = [...new Set(parts.map(Number))].sort((a, b) => a - b);
  return days.length <= 10 && days.every((day) => day >= 1 && day <= 365) ? days : null;
}

export const formatDays = (days: readonly number[] | null | undefined): string => (days ?? []).join(", ");
