import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import Geolocation from "../geolocation/+page.svelte";
import Sms from "../sms/+page.svelte";
import Smtp from "../smtp/+page.svelte";
import Storage from "../storage/+page.svelte";

const settings = {
  email: { provider: "smtp", smtp_host: "mail.example", smtp_port: "2525", from_name: "Acme" },
  sms: { twilio_enabled: true, twilio_account_sid: "AC1", twilio_from_number: "+1" },
  storage: { provider: "s3", bucket: "acme", region: "eu-west-1" },
  geolocation: { download_url: "https://example.com/db.mmdb" }
};

let load: () => Promise<unknown>;
const apiPut = vi.fn(async (_path: string, _body: unknown) => ({}));

vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiGet: () => load(),
  apiPut: (path: string, body: unknown) => apiPut(path, body)
}));

let page: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function clickSave(): Promise<void> {
  for (const button of document.querySelectorAll("button")) {
    if (button.textContent?.trim() === "Save") {
      button.click();
    }
  }
  await settle();
}

beforeEach(() => {
  apiPut.mockClear();
  vi.stubGlobal("alert", () => {});
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
});

it("tells that the license key is set, and an empty field keeps it", async () => {
  const withKey = (set: boolean) => ({
    data: { geolocation: { ...settings.geolocation, maxmind_license_key_set: set } }
  });
  load = () => Promise.resolve(withKey(true));
  page = mount(Geolocation, { target: document.body });
  await settle();
  expect(document.body.textContent).toContain("Saved key");
  expect(document.querySelector('[aria-label="Delete key"]')).not.toBeNull();

  await clickSave();
  expect(apiPut).toHaveBeenCalledWith("/server/settings/geolocation", { download_method: "maxmind" });

  unmount(page);
  load = () => Promise.resolve(withKey(false));
  page = mount(Geolocation, { target: document.body });
  await settle();
  expect(document.body.textContent).not.toContain("Saved key");
});

describe.each([
  ["smtp", Smtp, { smtp_host: "mail.example", smtp_port: "2525", from_name: "Acme" }],
  ["sms", Sms, { twilio_account_sid: "AC1", twilio_from_number: "+1" }],
  ["storage", Storage, { provider: "s3", s3_bucket: "acme", s3_region: "eu-west-1" }],
  ["geolocation", Geolocation, { download_url: "https://example.com/db.mmdb" }]
])("%s", (_name, Page, saved) => {
  it("shows an error instead of the form when the settings do not load", async () => {
    load = () => Promise.reject(new ApiError(500, "Failed to load settings"));
    page = mount(Page, { target: document.body });
    await settle();
    await clickSave();

    expect(document.querySelector('[role="alert"]')?.textContent).toContain("Failed to load the settings");
    expect(document.querySelectorAll("input, select, button")).toHaveLength(0);
    expect(apiPut).not.toHaveBeenCalled();
  });

  it("does not save before the settings are loaded", async () => {
    let answer = (_value: unknown): void => {};
    load = () => new Promise((resolve) => (answer = resolve));
    page = mount(Page, { target: document.body });
    await settle();
    await clickSave();
    expect(apiPut).not.toHaveBeenCalled();

    answer({ data: settings });
    await settle();
    await clickSave();
    expect(apiPut).toHaveBeenCalledWith(expect.any(String), expect.objectContaining(saved));
    expect(document.querySelector('[role="alert"]')).toBeNull();
  });
});
