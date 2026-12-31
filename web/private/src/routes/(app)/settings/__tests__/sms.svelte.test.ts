import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import Sms from "../sms/+page.svelte";
import { settle } from "./answers";
import { input, shown, submit, type } from "./forms";

const sms = { twilio_enabled: true, twilio_account_sid: "AC1", twilio_from_number: "+1", twilio_auth_token_set: true };

const apiPut = vi.fn();
const apiPost = vi.fn();
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => ({ data: { sms } }),
  apiPut: (path: string, data: object) => apiPut(path, data),
  apiPost: (path: string, data: object) => apiPost(path, data)
}));

beforeEach(async () => {
  setLocale("en");
  apiPut.mockReset().mockResolvedValue({});
  apiPost.mockReset().mockResolvedValue({});
  page = mount(Sms, { target: document.body });
  await settle();
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("keeps the saved token while the field is empty", async () => {
  expect(input("token").value).toBe("");

  await submit(input("token").form!);

  expect(apiPut).toHaveBeenCalledExactlyOnceWith("/server/settings/sms", {
    twilio_enabled: true,
    twilio_account_sid: "AC1",
    twilio_from_number: "+1"
  });
});

it("sends a new token", async () => {
  type("token", "secret");

  await submit(input("token").form!);

  expect(apiPut.mock.calls[0][1]).toMatchObject({ twilio_auth_token: "secret" });
});

it("shows what Twilio has answered to the test and keeps the form", async () => {
  apiPost.mockRejectedValue(new ApiError(400, "x", "validation_failed", { error: "The number is not valid" }));
  type("to", "+15550000000");

  await submit(input("to").form!);

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/server/settings/sms/test", {
    to_phone: "+15550000000",
    message: ""
  });
  expect(shown()).toContain("The SMS was not sent. The number is not valid");
  expect(input("to").value).toBe("+15550000000");
  expect(apiPut).not.toHaveBeenCalled();
});
