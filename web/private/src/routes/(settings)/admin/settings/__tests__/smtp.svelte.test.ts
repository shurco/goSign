import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { messages } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import Smtp from "../smtp/+page.svelte";

const email = {
  provider: "smtp",
  smtp_host: "mail.example",
  smtp_port: "465",
  smtp_user: "robot",
  smtp_tls: "tls",
  smtp_auth: "login",
  smtp_pass_set: true,
  from_email: "from@example.com",
  from_name: "Acme"
};
const form = {
  smtp_host: "mail.example",
  smtp_port: "465",
  smtp_user: "robot",
  smtp_pass: "",
  smtp_tls: "tls",
  smtp_auth: "login",
  from_email: "from@example.com",
  from_name: "Acme"
};

const api = { apiGet: vi.fn(), apiPut: vi.fn(), apiPost: vi.fn() };

vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiGet: (...args: unknown[]) => api.apiGet(...args),
  apiPut: (...args: unknown[]) => api.apiPut(...args),
  apiPost: (...args: unknown[]) => api.apiPost(...args)
}));

const alert = vi.fn();
let page: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function click(text: string): Promise<void> {
  const button = [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text);
  button?.click();
  await settle();
}

function field(label: string): HTMLInputElement | HTMLSelectElement {
  const control = [...document.querySelectorAll(".ui-form-control")].find((c) =>
    c.textContent?.trim().startsWith(label)
  );
  return control!.querySelector("input, select")!;
}

async function choose(label: string, value: string): Promise<void> {
  const control = field(label);
  control.value = value;
  control.dispatchEvent(new Event(control.tagName === "SELECT" ? "change" : "input", { bubbles: true }));
  await settle();
}

async function open(settings: object = email): Promise<void> {
  api.apiGet.mockResolvedValue({ data: { email: settings } });
  page = mount(Smtp, { target: document.body });
  await settle();
}

beforeEach(() => {
  alert.mockClear();
  Object.values(api).forEach((mock) => mock.mockReset().mockResolvedValue({}));
  vi.stubGlobal("alert", alert);
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
});

it("shows and saves the encryption and the sign-in", async () => {
  await open();
  expect(field("Encryption").value).toBe("tls");
  expect(field("Sign-in").value).toBe("login");
  expect(document.body.textContent).toContain("A password is saved.");

  await choose("Encryption", "starttls");
  await choose("Sign-in", "auto");
  await choose("Password", "new-password");
  await click("Save");
  expect(api.apiPut).toHaveBeenCalledWith("/server/settings/email", {
    ...form,
    provider: "smtp",
    smtp_pass: "new-password",
    smtp_tls: "starttls",
    smtp_auth: "auto"
  });
  expect(alert).toHaveBeenCalledWith("SMTP settings saved successfully");
  expect(field("Password").value).toBe("");
});

it("asks for no user and no password without a sign-in", async () => {
  await open({ ...email, smtp_pass_set: false });
  expect(document.body.textContent).not.toContain("A password is saved.");
  await choose("Sign-in", "none");
  expect(field("Username").disabled).toBe(true);
  expect(field("Password").disabled).toBe(true);
});

it("sends a test email with the values of the form", async () => {
  await open();
  api.apiPost.mockResolvedValue({ data: { to: "admin@example.com" } });
  await click("Send test email");
  expect(api.apiPost).toHaveBeenCalledWith("/server/settings/email/test", { ...form, to_email: "" });
  expect(alert).toHaveBeenCalledWith("Test email sent to admin@example.com");
  expect(api.apiPut).not.toHaveBeenCalled();
});

it.each([
  [
    new ApiError(502, "535 5.7.8 bad", "smtp_failed", { stage: "login", error: "535 5.7.8 bad" }),
    "Signing in to the mail server failed: 535 5.7.8 bad"
  ],
  [new ApiError(400, "a password needs", "smtp_auth_insecure"), "A password needs an encrypted connection"],
  [new ApiError(400, "incomplete", "validation_failed"), "and the password. (incomplete)"],
  [new ApiError(500, "Internal server error", "internal"), "Internal server error"],
  [new TypeError("Failed to fetch"), "Network error"]
])("tells why the test failed: %s", async (error, text) => {
  await open();
  api.apiPost.mockRejectedValue(error);
  await click("Send test email");
  expect(alert).toHaveBeenCalledWith(expect.stringContaining(text));
});

it.each([
  [new ApiError(400, "a password needs", "smtp_auth_insecure"), "A password needs an encrypted connection"],
  [new ApiError(400, "enter it", "smtp_password_required"), "Enter the password again"],
  [
    new ApiError(400, "the port must be a number from 1 to 65535", "validation_failed"),
    "Failed to save SMTP settings (the port must be a number from 1 to 65535)"
  ]
])("tells why the settings are not saved: %s", async (error, text) => {
  await open();
  api.apiPut.mockRejectedValue(error);
  await click("Save");
  expect(alert).toHaveBeenCalledWith(expect.stringContaining(text));
});

it("has every text in all languages", () => {
  const keys = (locale: string) =>
    Object.keys(messages[locale].settings).filter((key) => /^(smtp|testEmail)/.test(key) || key === "starttls");
  expect(Object.keys(messages)).toHaveLength(7);
  for (const locale of Object.keys(messages)) {
    expect(keys(locale).sort(), locale).toEqual(keys("en").sort());
    expect(Object.keys((messages[locale].settings as Record<string, object>).smtpStage)).toEqual([
      "connect",
      "tls",
      "login",
      "send"
    ]);
  }
});
