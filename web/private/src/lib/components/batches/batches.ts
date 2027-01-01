// Bulk sends: what the server says about one, and what the screen makes of it.

import { t } from "@/i18n/index.svelte";
import { apiGet, apiPost, apiPut } from "@/services/api";
import type { ListPart } from "@/services/list";
import { progressSteps, type InkStep } from "@/ui/ink";

/** The largest file that the server takes, see internal/batch. */
export const MAX_CSV_BYTES = 2 * 1024 * 1024;

export type BatchState = "draft" | "checked" | "running" | "done" | "cancelled";

export interface Counts {
  ready: number;
  invalid: number;
  sent: number;
  failed: number;
  cancelled: number;
}

export interface BatchItem {
  id: string;
  /** Null once the template is gone */
  template_id: string | null;
  template_name: string;
  file_name: string;
  state: BatchState;
  /** Rows of the file */
  total: number;
  counts: Counts;
  created_at: string;
  /** When the columns and the data of the rows were erased, else null */
  data_erased_at: string | null;
}

/** Something that a column of the file can give: a contact of a signer, or the value of a field. */
export interface Target {
  key: string;
  type: string;
  role_id: string;
  role: string;
  /** Of the field, empty for a contact */
  name: string;
  required: boolean;
}

export interface Batch extends BatchItem {
  columns: string[];
  /** The cells of the first row */
  sample: string[];
  targets: Target[];
  /** Empty until the columns are chosen */
  mapping: Record<string, number>;
}

export interface Row {
  /** As a spreadsheet counts it: the header is row 1 */
  row: number;
  state: "new" | "ready" | "invalid" | "sent" | "failed" | "cancelled";
  data: string[];
  errors: { target?: string; code: string; message: string }[] | null;
}

/**
 * The server gives the signer of an imported form no name: the screens name them, as the editor does. The
 * contacts of the signers come first among the targets, in the order of the signers.
 */
export function namedTargets(batch: Batch): Batch {
  const signers = [...new Set(batch.targets?.map((target) => target.role_id))];
  const targets = batch.targets?.map((target) =>
    target.role
      ? target
      : { ...target, role: t("layout.signerNumber", { number: signers.indexOf(target.role_id) + 1 }) }
  );
  return { ...batch, targets };
}

const path = (id: string) => `/batches/${encodeURIComponent(id)}`;
const query = (params: Record<string, string>) => {
  const text = new URLSearchParams(Object.entries(params).filter(([, value]) => value)).toString();
  return text && `?${text}`;
};

export const listBatches = async (cursor = "") =>
  (await apiGet<ListPart<BatchItem>>(`/batches${query({ cursor })}`)).data;

export const loadBatch = async (id: string) => namedTargets((await apiGet<Batch>(path(id))).data);

export const loadRows = async (id: string, state: "invalid" | "failed", cursor = "") =>
  (await apiGet<ListPart<Row>>(`${path(id)}/rows${query({ state, cursor })}`)).data;

export async function uploadBatch(file: File, templateId: string, encoding: string): Promise<Batch> {
  const form = new FormData();
  form.append("template_id", templateId);
  if (encoding) {
    form.append("encoding", encoding);
  }
  form.append("file", file);
  return namedTargets((await apiPost<Batch>("/batches", form)).data);
}

export const saveMapping = async (id: string, mapping: Record<string, number>) =>
  namedTargets((await apiPut<Batch>(`${path(id)}/mapping`, { mapping })).data);

export const startBatch = async (id: string) => namedTargets((await apiPost<Batch>(`${path(id)}/start`)).data);

export const cancelBatch = async (id: string) => namedTargets((await apiPost<Batch>(`${path(id)}/cancel`)).data);

/** What the person has gone to by a button, where the state of the batch allows two screens. */
export type View = "columns" | "send" | null;

/** The number of the step on the screen, from 0: file, columns, check, send. */
export function stepOf(batch: Pick<Batch, "state" | "data_erased_at"> | null, view: View): number {
  // A list that was never sent and has no data left begins again with its file
  if (!batch || (batch.data_erased_at && (batch.state === "draft" || batch.state === "checked"))) {
    return 0;
  }
  if (batch.state === "draft") {
    return 1;
  }
  if (batch.state !== "checked") {
    return 3;
  }
  return view === "columns" ? 1 : view === "send" ? 3 : 2;
}

/** How far the sending is, and the line that shows it. */
export function progressOf(counts: Counts, state: BatchState): { sent: number; total: number; steps: InkStep[] } {
  const { ready, sent, failed, cancelled } = counts;
  const total = ready + sent + failed + cancelled;
  const gone: InkStep["state"] = state === "done" ? "done" : "open";
  const rest: InkStep["state"] = state === "running" ? "waiting" : "declined";
  return { sent, total, steps: progressSteps(sent, total, gone, rest) };
}

export function targetLabel(target: Target, manyRoles: boolean): string {
  const contact = target.key.startsWith("signer.");
  const what = contact
    ? t(
        `batches.mapping.${target.type === "signer_name" ? "name" : target.type === "signer_email" ? "email" : "phone"}`
      )
    : target.name.trim() || t("ui.noName");
  return contact || manyRoles ? t("batches.mapping.label", { role: target.role, what }) : what;
}

export const hasManyRoles = (targets: readonly Target[]) => new Set(targets.map((target) => target.role_id)).size > 1;

/** The codes of a row that have a text of their own, see internal/batch/check.go. */
const ROW_CODES = ["required", "invalid_email", "invalid_value", "too_long", "too_many_cells", "send_failed"];

/** What is wrong with a row, with the cell that each problem is about. The server writes in English. */
export function rowProblems(batch: Batch, row: Row): { why: string; value: string }[] {
  const manyRoles = hasManyRoles(batch.targets);
  return (row.errors ?? []).map(({ target: key, code }) => {
    const known = code === "invalid_default" ? "invalid_value" : code;
    // Every other code is a problem of the template, which a row cannot solve
    const text = ROW_CODES.includes(known) ? known : "invalid";
    const why = t(`batches.why.${text}`);
    const target = batch.targets.find((other) => other.key === key);
    const column = key ? batch.mapping[key] : undefined;
    if (!target || column === undefined) {
      return { why, value: "" };
    }
    const cell = row.data[column] || t("batches.check.empty");
    return { why, value: t("batches.check.value", { field: targetLabel(target, manyRoles), value: cell }) };
  });
}

/** The row under the header as it reads in an encoding, to choose the right one by. */
export async function firstDataLine(file: File, encoding: string): Promise<string> {
  const start = await file.slice(0, 8192).arrayBuffer();
  return new TextDecoder(encoding).decode(start).split(/\r\n|\r|\n/)[1] ?? "";
}
