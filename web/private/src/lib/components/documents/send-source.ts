// What the send page starts from: a template, a draft, a document to repeat, or what was kept
// while the sender was in the editor.

import type { Form } from "@/editor/form";
import { loadTemplate } from "@/editor/api";
import { namedRoles } from "@/editor/commands/people";
import { ApiError, apiGet } from "@/services/api";
import { sessionIds } from "@/utils/auth";
import type { DocumentDetail } from "./detail";
import { formatDays, type DocumentDefaults } from "./reminders";
import { dayIn, peopleOf, type Mode, type Person } from "./send";

export interface Source {
  /** Of the draft that is written to, empty for a new one */
  id: string;
  templateId: string;
  /** A form of the document itself, which takes the place of a template */
  own: Form | null;
  /** Roles and fields of what is sent, null while nothing is chosen */
  form: Form | null;
  templateName: string;
  title: string;
  message: string;
  locale: string;
  /** YYYY-MM-DD or empty */
  date: string;
  /** Days of the automatic reminders as typed, "3, 7" */
  reminders: string;
  mode: Mode;
  people: Person[];
  /** The screen has what is stored nowhere yet, so it is written at once */
  unsaved: boolean;
}

export interface Kept {
  templateId: string;
  /** Of the draft, empty if none is stored */
  id: string;
  message: string;
  date: string;
  reminders: string;
  mode: Mode;
  people: Person[];
}

interface Stored extends DocumentDetail {
  template_id: string | null;
  message: string;
  locale: string;
  form: Form | null;
  reminder_days?: number[];
}

const keptKey = (): string => {
  const { organization, user } = sessionIds();
  return `send:${organization}:${user}`;
};

/** Keeps the people for the way back from the editor. They stay in this tab only. */
export function keep(kept: Kept): void {
  try {
    sessionStorage.setItem(keptKey(), JSON.stringify(kept));
  } catch (error) {
    console.error("Failed to keep the signers:", error); // the storage is full or closed
  }
}

export const forget = (): void => sessionStorage.removeItem(keptKey());

/** What was kept for this template, only once. */
function take(templateId: string): Kept | null {
  try {
    const kept = JSON.parse(sessionStorage.getItem(keptKey()) ?? "null") as Kept | null;
    if (kept?.templateId !== templateId) {
      return null;
    }
    forget();
    return kept;
  } catch {
    return null;
  }
}

async function template(id: string): Promise<{ name: string; content: Form } | null> {
  try {
    return await loadTemplate(id);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      return null; // another one can be chosen
    }
    throw error;
  }
}

/**
 * Reads the address of the page. `sent` names a draft that is not a draft any more.
 * A missing draft or document is an ApiError with 404.
 */
export async function loadSource(
  params: Pick<URLSearchParams, "get">,
  zone: string
): Promise<Source | { sent: string }> {
  const chosen = params.get("template") ?? "";
  const kept = chosen ? take(chosen) : null;
  const draftId = kept?.id || params.get("draft") || "";
  const documentId = draftId || params.get("from") || "";
  const doc = documentId ? (await apiGet<Stored>(`/documents/${encodeURIComponent(documentId)}`)).data : null;
  if (draftId && doc && doc.status !== "draft") {
    // Kept for a draft that has been sent since: the template starts anew
    return kept ? loadSource(params, zone) : { sent: doc.id };
  }

  // A new document starts with the deadline and the reminders of the organization
  const defaults = draftId || kept ? null : (await apiGet<DocumentDefaults>("/settings/documents")).data;
  const deadline = defaults?.expire_days ? dayIn(Date.now() + defaults.expire_days * 86_400_000, zone) : "";
  const start = draftId && doc?.expires_at ? dayIn(new Date(doc.expires_at), zone) : deadline;

  // A template that the sender has just chosen takes the place of what the draft has
  const own = chosen ? null : (doc?.form ?? null);
  let templateId = own ? "" : chosen || (doc?.template_id ?? "");
  const found = templateId ? await template(templateId) : null;
  if (templateId && !found) {
    templateId = "";
  }
  const content = own ?? found?.content ?? null;
  const form = content && { ...content, roles: namedRoles(content.roles) };

  const signers = (doc?.signers ?? []).toSorted((a, b) => a.position - b.position);
  const together = signers.length > 1 && new Set(signers.map((s) => s.position)).size === 1;
  const stored = signers.map(({ role_id, name, email, phone }) => ({ role_id, name, email, phone }));
  const people = kept?.people ?? stored;

  return {
    id: draftId,
    templateId,
    own,
    form,
    templateName: found?.name ?? (own ? doc!.title : ""),
    title: (chosen ? "" : doc?.title) || found?.name || "",
    message: kept?.message ?? doc?.message ?? "",
    locale: doc?.locale ?? "",
    date: kept?.date ?? start,
    reminders: kept?.reminders ?? formatDays((draftId ? doc : defaults)?.reminder_days),
    mode: kept?.mode ?? (together ? "parallel" : "sequential"),
    people: form ? peopleOf(form.roles, people) : people,
    unsaved: !!kept && !!form
  };
}
