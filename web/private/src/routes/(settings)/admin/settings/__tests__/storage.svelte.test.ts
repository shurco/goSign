import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import Storage from "../storage/+page.svelte";

const saved = {
  provider: "s3",
  bucket: "acme",
  region: "eu-west-1",
  endpoint: "http://minio:9000",
  secret_access_key_set: true
};
const form = {
  provider: "s3",
  bucket: "acme",
  region: "eu-west-1",
  endpoint: "http://minio:9000",
  access_key_id: "",
  secret_access_key: ""
};

const apiPost = vi.fn();
const apiPut = vi.fn();
vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiGet: async () => ({ data: { storage: saved } }),
  apiPost: (path: string, body: object) => apiPost(path, { ...body }),
  apiPut: (path: string, body: object) => apiPut(path, { ...body })
}));

const alert = vi.fn();
let page: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function click(text: string): Promise<void> {
  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!.click();
  await settle();
}

beforeEach(async () => {
  apiPost.mockReset();
  apiPut.mockReset();
  alert.mockClear();
  vi.stubGlobal("alert", alert);
  vi.spyOn(console, "error").mockImplementation(() => {});
  page = mount(Storage, { target: document.body });
  await settle();
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
});

it("checks the storage of the form and tells the result", async () => {
  apiPost.mockResolvedValueOnce({ data: { status: "success", warning: "" } });
  await click("Check storage");
  expect(apiPost).toHaveBeenCalledWith("/server/settings/storage/test", form);
  expect(alert).toHaveBeenLastCalledWith("The storage works: a test file was written, read and deleted.");

  apiPost.mockResolvedValueOnce({ data: { status: "success", warning: "delete: AccessDenied" } });
  await click("Check storage");
  expect(alert).toHaveBeenLastCalledWith(expect.stringContaining("(delete: AccessDenied)"));
  expect(apiPut).not.toHaveBeenCalled();
});

it.each([
  [
    new ApiError(502, "x", "storage_failed", { error: "write: InvalidAccessKeyId" }),
    "The storage check failed (write: InvalidAccessKeyId)"
  ],
  [
    new ApiError(400, "x", "storage_secret_required"),
    "The saved secret works only with the saved address and access key. Enter the access key and the secret again."
  ],
  [new ApiError(500, "x", "internal"), "The storage check failed"]
])("tells why the check failed: %s", async (error, text) => {
  apiPost.mockRejectedValueOnce(error);
  await click("Check storage");
  expect(alert).toHaveBeenLastCalledWith(text);
});

it("shows that a key is saved and saves the fields that the server knows", async () => {
  expect(document.body.textContent).toContain("A key is saved.");
  apiPut.mockResolvedValueOnce({});
  await click("Save");
  expect(apiPut).toHaveBeenCalledWith("/server/settings/storage", form);
});
