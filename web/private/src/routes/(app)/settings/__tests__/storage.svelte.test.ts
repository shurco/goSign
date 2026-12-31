import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import Storage from "../storage/+page.svelte";
import { settle } from "./answers";
import { input, press, shown, submit, type } from "./forms";

const s3 = {
  provider: "s3",
  bucket: "acme",
  region: "eu-west-1",
  endpoint: "http://minio:9000",
  secret_access_key_set: true
};
/** Without the two keys: the server keeps the saved ones */
const body = { provider: "s3", bucket: "acme", region: "eu-west-1", endpoint: "http://minio:9000" };

const warning = "do not move by themselves";
const apiPut = vi.fn();
const apiPost = vi.fn();
let storage: object;
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => ({ data: { storage } }),
  apiPut: (path: string, data: object) => apiPut(path, data),
  apiPost: (path: string, data: object) => apiPost(path, data)
}));

/** The question about the move: the guard of unsaved input has a dialog of its own */
const dialog = () => [...document.querySelectorAll("dialog")].find((d) => d.textContent?.includes(warning))!;
const form = () => document.querySelector<HTMLFormElement>("form.fields")!;

async function open(saved: object): Promise<void> {
  storage = saved;
  page = mount(Storage, { target: document.body });
  await settle();
}

function choose(provider: string): void {
  document.querySelector<HTMLInputElement>(`input[type="radio"][value="${provider}"]`)!.click();
  flushSync();
}

beforeEach(() => {
  setLocale("en");
  apiPut.mockReset().mockResolvedValue({});
  apiPost.mockReset().mockResolvedValue({ data: { warning: "" } });
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("saves the names of the API and keeps the saved keys", async () => {
  await open(s3);
  expect([input("key-id").value, input("secret").value]).toEqual(["", ""]);

  await submit(form());

  expect(apiPut).toHaveBeenCalledExactlyOnceWith("/server/settings/storage", body);
});

it("sends new keys", async () => {
  await open(s3);
  type("key-id", "AKIA");
  type("secret", "hidden");

  await submit(form());

  expect(apiPut.mock.calls[0][1]).toEqual({ ...body, access_key_id: "AKIA", secret_access_key: "hidden" });
});

it("warns that old files stay before the storage changes", async () => {
  await open(s3);
  choose("local");

  await submit(form());

  expect(dialog().open).toBe(true);
  expect(apiPut).not.toHaveBeenCalled();

  await submit(dialog().querySelector("form")!);

  expect(apiPut).toHaveBeenCalledExactlyOnceWith("/server/settings/storage", { provider: "local" });
});

it("checks the storage of the form and saves nothing", async () => {
  apiPost.mockRejectedValue(new ApiError(502, "x", "storage_failed", { error: "write: AccessDenied" }));
  await open(s3);
  type("bucket", "other");

  await press("Check the access");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/server/settings/storage/test", { ...body, bucket: "other" });
  expect(shown()).toContain("(write: AccessDenied)");
  expect(input("bucket").value).toBe("other");
  expect(apiPut).not.toHaveBeenCalled();
});

it("takes the result of a check away when another storage is chosen", async () => {
  await open({ provider: "local" });

  press("Check the access");
  await settle();
  expect(document.body.textContent).toContain("The storage works");
  choose("s3");

  expect(document.body.textContent).not.toContain("The storage works");
});
