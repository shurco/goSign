// The rules of the send page: who is asked, what stops the sending and what the server gets.

import { t } from "@/i18n/index.svelte";
import type { Form, Role } from "@/editor/form";
import { parseDays } from "./reminders";

export interface Person {
  role_id: string;
  name: string;
  email: string;
  phone: string;
}

export type Mode = "sequential" | "parallel";

/** "send" writes to those with an address, "links" writes to nobody: the sender passes the links on. */
export type Way = "send" | "links";

/** `field` is "document", "date", "reminders" or "signer-<index>-email": the place where the text stands. */
export interface Problem {
  field: string;
  text: string;
}

export interface SendInput {
  /** There is a document to send */
  chosen: boolean;
  people: readonly Person[];
  /** YYYY-MM-DD or empty, and the current day, both in the zone of the organization */
  date: string;
  today: string;
  /** The days of the reminders as typed */
  reminders?: string;
}

const EMAIL = /^[^\s@<>(),;:"]+@[^\s@<>(),;:"]+\.[^\s@<>(),;:".]+$/;

export const isEmail = (value: string): boolean => EMAIL.test(value.trim());

export function checkSend({ chosen, people, date, today, reminders = "" }: SendInput, way: Way): Problem[] {
  const problems: Problem[] = [];
  if (!chosen) {
    problems.push({ field: "document", text: t("send.errors.document") });
  }
  people.forEach((person, i) => {
    const email = person.email.trim();
    const add = (key: string) =>
      problems.push({ field: `signer-${i}-email`, text: t(`send.errors.${key}`, { n: i + 1 }) });
    if (email && !isEmail(email)) {
      add("wrongEmail");
    } else if (way === "send" && !email && !person.phone.trim()) {
      add("needEmail");
    }
  });
  if (date && date < today) {
    problems.push({ field: "date", text: t("send.errors.date") });
  }
  if (!parseDays(reminders)) {
    problems.push({ field: "reminders", text: t("reminders.fieldError") });
  }
  return problems;
}

/** What the sender should know and can still send with. */
export function sendWarnings(people: readonly Person[], form: Form): string[] {
  const warnings: string[] = [];
  const seen = new Map<string, number>();
  people.forEach((person, i) => {
    const email = person.email.trim().toLowerCase();
    const first = email ? seen.get(email) : undefined;
    if (first !== undefined) {
      warnings.push(t("send.warnings.sameEmail", { first, second: i + 1 }));
    } else if (email) {
      seen.set(email, i + 1);
    } else if (person.phone.trim()) {
      warnings.push(t("send.warnings.noEmail", { n: i + 1 }));
    }
  });
  if (!form.fields.some((field) => field.type === "signature" || field.type === "initials")) {
    warnings.push(t("send.warnings.noSignature"));
  }
  if (form.fields.some((field) => field.look?.methods?.join() === "drawn")) {
    warnings.push(t("send.warnings.drawnOnly"));
  }
  return warnings;
}

/**
 * One person for every role. The order of the sender and what they have typed stay. Roles of another
 * document get the typed people in the order of the list.
 */
export function peopleOf(roles: readonly Role[], before: readonly Person[]): Person[] {
  const ids = new Set(roles.map((role) => role.id));
  const kept = before.filter((person) => ids.has(person.role_id));
  const spare = before.filter((person) => !ids.has(person.role_id) && (person.name || person.email || person.phone));
  const added = roles
    .filter((role) => !kept.some((person) => person.role_id === role.id))
    .map((role) => ({ name: "", email: "", phone: "", ...spare.shift(), role_id: role.id }));
  return [...kept, ...added];
}

/** The signers as the server takes them. An address that is not finished is not sent yet. */
export function draftBody(people: readonly Person[], mode: Mode, way: Way) {
  return people.map((person, i) => {
    const email = isEmail(person.email) ? person.email.trim() : "";
    return {
      role_id: person.role_id,
      name: person.name.trim(),
      email,
      phone: person.phone.trim(),
      delivery: way === "send" && email ? "email" : "link",
      position: mode === "parallel" ? 1 : i + 1
    };
  });
}

/** The day of a moment in a zone, as YYYY-MM-DD. */
export function dayIn(moment: Date | number, zone: string): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: zone, year: "numeric", month: "2-digit", day: "2-digit" }).format(
    moment
  );
}

/** How far the zone is ahead of UTC at that moment, in ms. */
function offset(moment: number, zone: string): number {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat("en-US", {
      timeZone: zone,
      hourCycle: "h23",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit"
    })
      .formatToParts(moment)
      .map(({ type, value }) => [type, Number(value)])
  );
  return Date.UTC(parts.year, parts.month - 1, parts.day, parts.hour, parts.minute, parts.second) - moment;
}

/** The last second of a day in a zone. */
export function endOfDay(date: string, zone: string): string {
  const wall = Date.parse(`${date}T23:59:59Z`);
  // Twice: the clock may change between the guess and the answer
  const guess = wall - offset(wall, zone);
  return new Date(wall - offset(guess, zone)).toISOString();
}
