import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import { dismiss, undo } from "@/ui/toast.svelte";
import Geolocation from "../geolocation/+page.svelte";
import { settle } from "./answers";
import { input, press, shown, submit, type } from "./forms";

const geolocation = {
  maxmind_license_key_set: true,
  download_url: "https://example.com/db.tar.gz",
  last_updated_at: "2026-12-02T04:10:00Z",
  last_updated_source: "maxmind"
};

const calls: string[] = [];
const apiPut = vi.fn();
const apiPost = vi.fn();
const apiDelete = vi.fn();
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => ({ data: { geolocation } }),
  apiPut: (path: string, data: object) => (calls.push("put"), apiPut(path, data)),
  apiPost: (path: string, data: object) => apiPost(path, data),
  apiDelete: (path: string) => (calls.push("delete"), apiDelete(path))
}));

beforeEach(async () => {
  setLocale("en");
  calls.length = 0;
  [apiPut, apiPost, apiDelete].forEach((mock) => mock.mockReset().mockResolvedValue({}));
  page = mount(Geolocation, { target: document.body });
  await settle();
});

afterEach(() => {
  undo();
  dismiss();
  unmount(page);
  document.body.innerHTML = "";
});

it("shows that a key is saved, never the key, and the last update", () => {
  expect(shown()).toContain("A key is saved");
  expect(shown()).toContain("Source: MaxMind.");
  expect(input("key").value).toBe("");
  expect(input("url").value).toBe(geolocation.download_url);
});

it("keeps the saved key while the field is empty", async () => {
  await submit(input("key").form!);

  expect(apiPut).toHaveBeenCalledExactlyOnceWith("/server/settings/geolocation", { download_method: "maxmind" });
});

it("removes the saved link and keeps the way of downloading", async () => {
  type("url", "");

  await submit(input("url").form!);

  expect(apiPut).toHaveBeenCalledExactlyOnceWith("/server/settings/geolocation", { download_url: "" });
});

it("deletes the key later, and before anything else is saved", async () => {
  await press("Delete key");

  expect(apiDelete).not.toHaveBeenCalled();
  expect(shown()).not.toContain("A key is saved");

  type("key", "new-key");
  await submit(input("key").form!);

  expect(apiDelete).toHaveBeenCalledExactlyOnceWith("/server/settings/geolocation/maxmind-key");
  expect(calls).toEqual(["delete", "put"]);
});

it("updates from MaxMind and tells a failure in plain words", async () => {
  const raw = "rpc error: code = Internal desc = 401 Unauthorized";
  apiPost.mockRejectedValue(new ApiError(400, raw, "validation_failed", { error: raw }));

  await press("Update now");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/server/settings/geolocation/download", {
    method: "maxmind",
    force: true
  });
  expect(shown()).toContain("The database was not downloaded.");
  expect(shown()).not.toContain("rpc error");
});
