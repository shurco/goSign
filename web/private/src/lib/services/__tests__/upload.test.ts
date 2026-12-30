import { beforeEach, expect, it, vi } from "vitest";
import { apiPost, ApiError } from "@/services/api";
import { alertUploadWarnings, pdfForm, uploadErrorText } from "@/utils/file";

const sent: RequestInit[] = [];

vi.mock("@/utils/auth", () => ({
  fetchWithAuth: async (_url: string, options: RequestInit) => {
    sent.push(options);
    return new Response("{}");
  }
}));

const file = () => new File(["%PDF"], "a.pdf", { type: "application/pdf" });

beforeEach(() => {
  sent.length = 0;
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

it("says why a file is refused", () => {
  const refused = new ApiError(422, "server text", "pdf_value_without_appearance", { field: "city" });

  expect(uploadErrorText(refused, "fallback")).toContain('"city"');
  expect(uploadErrorText(new ApiError(404, "Template not found", "not_found"), "fallback")).toBe("Template not found");
  expect(uploadErrorText(undefined, "fallback")).toBe("fallback");
});

it("warns only if there is something to warn about", () => {
  const alerted = vi.fn();
  vi.stubGlobal("alert", alerted);

  alertUploadWarnings(undefined);
  alertUploadWarnings([]);
  alertUploadWarnings(["links_removed", "fonts_not_embedded"]);

  expect(alerted).toHaveBeenCalledOnce();
  expect(alerted.mock.calls[0][0].split("\n")).toHaveLength(2);
  vi.unstubAllGlobals();
});
