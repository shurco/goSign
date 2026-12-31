import { beforeEach, expect, it, vi } from "vitest";
import { apiPost, ApiError } from "@/services/api";
import { t } from "@/i18n/index.svelte";
import { alertUploadWarnings, downloadDocument, pdfForm, pdfRefusal, uploadErrorText } from "@/utils/file";
import { bar, dismiss } from "@/ui/toast.svelte";

const sent: RequestInit[] = [];
let answer = () => new Response("{}");

vi.mock("@/utils/auth", () => ({
  fetchWithAuth: async (_url: string, options: RequestInit) => {
    sent.push(options);
    return answer();
  }
}));

const file = () => new File(["%PDF"], "a.pdf", { type: "application/pdf" });

beforeEach(() => {
  sent.length = 0;
  answer = () => new Response("{}");
  dismiss();
});

it("sends the file and the fields as a form that the browser names", async () => {
  await apiPost("/templates/from-file", pdfForm(file(), { name: "Contract" }));

  const form = sent[0].body as FormData;
  expect(form.get("name")).toBe("Contract");
  expect((form.get("file") as File).name).toBe("a.pdf");
  expect(sent[0].headers).not.toHaveProperty("Content-Type");
});

it("still sends other data as JSON", async () => {
  await apiPost("/templates", { name: "Contract" });

  expect(sent[0].body).toBe('{"name":"Contract"}');
  expect(sent[0].headers).toHaveProperty("Content-Type", "application/json");
});

it("does not send a file that is no PDF or is over the limit of the server", () => {
  const sized = (size: number) => Object.defineProperty(file(), "size", { value: size });

  expect(pdfRefusal(sized(50 * 1024 * 1024))).toBeNull();
  expect(pdfRefusal(sized(50 * 1024 * 1024 + 1))).toBe(t("templates.pdfErrors.pdf_too_large"));
  expect(pdfRefusal(new File([], "a.png", { type: "image/png" }))).toBe(t("templates.invalidFileType"));
  expect(pdfRefusal(new File([], "A.PDF"))).toBeNull();
});

it("says why a file is refused", () => {
  const refused = new ApiError(422, "server text", "pdf_value_without_appearance", { field: "city" });

  expect(uploadErrorText(refused, "fallback")).toContain('"city"');
  expect(uploadErrorText(new ApiError(404, "Template not found", "not_found"), "fallback")).toBe("Template not found");
  expect(uploadErrorText(undefined, "fallback")).toBe("fallback");
});

it("warns only if there is something to warn about, until the warning is closed", () => {
  alertUploadWarnings(undefined);
  alertUploadWarnings([]);
  expect(bar.notice).toBeNull();

  alertUploadWarnings(["links_removed", "fonts_not_embedded"]);
  expect(bar.notice?.message.split("\n")).toHaveLength(2);
});

it.each(["file_not_ready", "seal_failed"])("says why there is no finished file: %s", async (code) => {
  answer = () => new Response(JSON.stringify({ code }), { status: 409 });

  await downloadDocument("7c1e", "Contract");

  expect(bar.notice).toEqual({ message: t(`apiErrors.${code}`), error: true });
});
