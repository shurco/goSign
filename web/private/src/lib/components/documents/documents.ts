// The list of /v1/documents and what a row of it can do.

import { t } from "@/i18n/index.svelte";
import { apiGet, apiPost } from "@/services/api";
import { toast } from "@/ui/toast.svelte";
import type { InkStep } from "@/ui/ink";
import { currentSigners, myTurn, unopenedDays } from "@/utils/status";

export interface DocumentSigner {
  id: string;
  name: string;
  state: "waiting" | "invited" | "opened" | "signed" | "declined";
  is_me: boolean;
}

export interface DocumentItem {
  id: string;
  title: string;
  status: "draft" | "sent" | "completed" | "declined" | "expired" | "voided";
  expires_at: string | null;
  created_at: string;
  last_event: { type: string; at: string } | null;
  signers: DocumentSigner[];
}

export type DocumentGroup = "mine" | "others" | "draft" | "archive";

export interface DocumentList {
  items: DocumentItem[];
  counts: Record<DocumentGroup, number>;
  next_cursor: string;
}

export async function fetchDocuments(
  filter: { group?: DocumentGroup; q?: string; cursor?: string; limit?: number } = {}
): Promise<DocumentList> {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(filter)) {
    if (value) {
      query.set(name, String(value));
    }
  }
  return (await apiGet<DocumentList>(query.size ? `/documents?${query}` : "/documents")).data;
}

const signerName = (signer: DocumentSigner): string =>
  signer.is_me ? t("docs.you") : signer.name.trim() || t("ui.noName");

export function inkSteps(doc: DocumentItem): InkStep[] {
  const states = { signed: "done", declined: "declined", invited: "next", opened: "next", waiting: "waiting" } as const;
  return doc.signers.map((signer) => ({ label: signerName(signer), state: states[signer.state] }));
}

/** The state of a document in words: they say what its colour says. */
export function stateWords(doc: DocumentItem, now: number): string {
  if (myTurn(doc)) {
    return t("docs.state.mine");
  }
  const days = unopenedDays(doc, now);
  if (days) {
    return t("docs.unopenedBy", { count: days, name: unopenedNames(doc) });
  }
  const asked = currentSigners(doc);
  return asked.length
    ? t("docs.waitingFor", { name: asked.map(signerName).join(", ") })
    : t(`docs.state.${doc.status}`);
}

export const signerNames = (doc: DocumentItem): string => doc.signers.map(signerName).join(", ");

/** Those who were invited and have not opened the document. */
export const unopenedNames = (doc: DocumentItem): string =>
  currentSigners(doc)
    .filter((signer) => signer.state === "invited")
    .map(signerName)
    .join(", ");

/** The link of a signer. The journal of the document keeps who asked for it, so ask only on a press. */
async function signerLink(doc: DocumentItem, signer: DocumentSigner): Promise<string> {
  return (await apiPost<{ link: string }>(`/documents/${doc.id}/signers/${signer.id}/link`)).data.link;
}

export async function openSigning(doc: DocumentItem): Promise<void> {
  const me = myTurn(doc);
  if (me) {
    window.location.assign(await signerLink(doc, me));
  }
}

/** Copies the links of those whose turn it is. Without a clipboard they are shown to be copied by hand. */
export async function copyLinks(doc: DocumentItem): Promise<void> {
  const links = await Promise.all(
    currentSigners(doc).map(async (signer) => ({ name: signerName(signer), url: await signerLink(doc, signer) }))
  );
  const text = links.length === 1 ? links[0].url : links.map(({ name, url }) => `${name}: ${url}`).join("\n");
  try {
    await navigator.clipboard.writeText(text);
    toast(t("docs.linksCopied"));
  } catch {
    toast(text, { keep: true });
  }
}

/** The caller has told about it before, while it could still be taken back: `init` comes from there. */
export async function remind(doc: DocumentItem, init: RequestInit): Promise<void> {
  await apiPost(`/documents/${doc.id}/remind`, undefined, init);
}
