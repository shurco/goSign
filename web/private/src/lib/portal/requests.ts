// The routes of a signer. The token in the address is the only proof.
import { ApiError, apiError, apiGet, apiPost, apiPut, apiUrl } from "@/services/api";
import type { Answers } from "@/editor/rules";
import type { SignData } from "./types";

/** The code of an error of the server, "network" if there was no answer. */
export function codeOf(error: unknown): string {
  if (error instanceof ApiError) {
    return error.code ?? "internal";
  }
  return error instanceof TypeError ? "network" : "internal";
}

const route = (token: string, tail = "") => `/sign/${encodeURIComponent(token)}${tail}`;

export async function loadDocument(token: string): Promise<SignData> {
  return (await apiGet<SignData>(route(token))).data;
}

export async function identify(token: string, name: string, email: string): Promise<void> {
  await apiPost(route(token, "/identify"), { name, email });
}

export interface Receipt {
  signed_at: string;
  signature_ids: string[];
  /** Empty if nobody is next or the name is not known */
  next_signer: string;
  completed: boolean;
  /** The finished document will be sent to the signer by email */
  mailed: boolean;
}

export async function complete(
  token: string,
  values: Answers,
  consent: { version: string; locale: string }
): Promise<Receipt> {
  return (await apiPost<Receipt>(route(token, "/complete"), { values, consent })).data;
}

export async function decline(token: string, reason: string): Promise<void> {
  await apiPost(route(token, "/decline"), { reason });
}

export async function markOpened(token: string): Promise<void> {
  await apiPost(route(token, "/open"));
}

/** The browser keeps a request alive after the page is gone only if its body is small. */
const KEEPALIVE_LIMIT = 60_000;

export async function saveDraft(token: string, values: Answers, leaving = false): Promise<void> {
  const small = new Blob([JSON.stringify(values)]).size < KEEPALIVE_LIMIT;
  await apiPut(route(token, "/draft"), { values }, leaving && small ? { keepalive: true } : undefined);
}

/** The logo as a data URL. The screens are built anew at every step, and no cache keeps the answer. */
export async function fetchLogo(token: string): Promise<string> {
  const response = await fetch(apiUrl(route(token, "/logo")));
  if (!response.ok) {
    throw await apiError(response);
  }
  const picture = await response.blob();
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(picture);
  });
}

/** A PDF of the signer: the document without answers, or the finished one. */
export async function fetchPdf(token: string, which: "document" | "file"): Promise<Blob> {
  const response = await fetch(apiUrl(route(token, `/${which}`)));
  if (!response.ok) {
    throw await apiError(response); // a plain link would show the JSON of the answer
  }
  return response.blob();
}

export interface UploadedFile {
  file_id: string;
  name: string;
  size: number;
  sha256: string;
}

/** XMLHttpRequest, because fetch does not tell how much of the file has gone. */
export function uploadFile(
  token: string,
  fieldId: string,
  file: File,
  onprogress: (share: number) => void
): Promise<UploadedFile> {
  const body = new FormData();
  body.append("field_id", fieldId);
  body.append("file", file);
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest();
    request.open("POST", apiUrl(route(token, "/files")));
    request.upload.onprogress = (event) => event.lengthComputable && onprogress(event.loaded / event.total);
    request.onerror = () => reject(new TypeError("No answer"));
    request.onload = () => {
      if (request.status >= 200 && request.status < 300) {
        const { file_id, name, size, sha256 } = JSON.parse(request.responseText).data;
        resolve({ file_id, name, size, sha256 });
      } else {
        void apiError(new Response(request.responseText, { status: request.status })).then(reject);
      }
    };
    request.send(body);
  });
}
