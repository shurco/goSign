import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import Smtp from "../smtp/+page.svelte";
import { pageForm, settle } from "./answers";
import { input, press, shown, submit, type } from "./forms";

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
/** The body of the form as it was loaded: no password, the server keeps the saved one */
const body = {
  smtp_host: "mail.example",
  smtp_port: "465",
  smtp_tls: "tls",
  smtp_auth: "login",
  smtp_user: "robot",
  from_email: "from@example.com",
  from_name: "Acme"
};

const api = { apiGet: vi.fn(), apiPut: vi.fn(), apiPost: vi.fn() };
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: (path: string) => api.apiGet(path),
  apiPut: (path: string, data: object) => api.apiPut(path, data),
  apiPost: (path: string, data: object) => api.apiPost(path, data)
}));

const save = () => submit(input("host").form!);

async function open(): Promise<void> {
  page = mount(Smtp, { target: document.body });
  await settle();
}

beforeEach(() => {
  setLocale("en");
  Object.values(api).forEach((mock) => mock.mockReset().mockResolvedValue({}));
  api.apiGet.mockResolvedValue({ data: { email } });
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("never shows the saved password and leaves it alone", async () => {
  await open();
  expect(input("password").value).toBe("");
  expect(shown()).toContain("Saved. Leave empty to keep it.");

  await save();

  expect(api.apiPut).toHaveBeenCalledExactlyOnceWith("/server/settings/email", { provider: "smtp", ...body });
});

it("reads the profile again, which says whether email can be sent", async () => {
  await open();
  await save();
  await settle();

  expect(api.apiGet).toHaveBeenCalledWith("/users/me");
});

it("sends a new password and empties the field", async () => {
  await open();
  type("password", "new-password");

  await save();

  expect(api.apiPut.mock.calls[0][1]).toMatchObject({ smtp_pass: "new-password" });
  expect(input("password").value).toBe("");
});

it("sends emptied fields, so that they are cleared", async () => {
  await open();
  type("user", "");
  type("from-email", "");
  type("from-name", "");

  await save();

  expect(api.apiPut.mock.calls[0][1]).toMatchObject({ smtp_user: "", from_email: "", from_name: "" });
});

it("sends a test email with the values of the form and saves nothing", async () => {
  api.apiPost.mockResolvedValue({ data: { to: "admin@example.com" } });
  await open();

  await press("Check the connection");

  expect(api.apiPost).toHaveBeenCalledExactlyOnceWith("/server/settings/email/test", { ...body, to_email: "" });
  expect(shown()).toContain("A test email has gone to admin@example.com.");
  expect(api.apiPut).not.toHaveBeenCalled();
});

it("sends the test, not the settings, on Enter in the address of the test", async () => {
  api.apiPost.mockResolvedValue({ data: { to: "me@example.com" } });
  await open();
  type("test-to", "me@example.com");

  await submit(input("test-to").form!);

  expect(api.apiPost).toHaveBeenCalledExactlyOnceWith("/server/settings/email/test", {
    ...body,
    to_email: "me@example.com"
  });
  expect(api.apiPut).not.toHaveBeenCalled();
});

it("shows the whole answer of the mail server and keeps the form", async () => {
  const answer = "535 5.7.8 Authentication credentials invalid";
  api.apiPost.mockRejectedValue(new ApiError(502, "x", "smtp_failed", { stage: "login", error: answer }));
  await open();
  type("host", "other.example");
  type("password", "typed");

  await press("Check the connection");

  expect(document.querySelector('[role="alert"]')?.textContent).toContain(
    `Signing in to the mail server failed: ${answer}`
  );
  expect([input("host").value, input("password").value]).toEqual(["other.example", "typed"]);
});

it("shows no form while the settings are not here", async () => {
  api.apiGet.mockRejectedValue(new ApiError(500, "x", "internal"));

  await open();

  expect(pageForm()).toBeNull();
  expect(document.querySelector('[role="alert"]')).not.toBeNull();
});
