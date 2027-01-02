import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import Oidc from "../oidc/+page.svelte";
import { settle } from "./answers";
import { input, press, shown, submit, type } from "./forms";

const saved = {
  issuer: "https://id.example.com",
  client_id: "firmisto",
  client_secret_set: true,
  button_label: "Acme ID",
  allowed_domains: ["example.com"],
  auto_create: false,
  default_role: "member",
  organization_id: "",
  trust_email: false,
  password_login: true,
  redirect_url: "https://app.example.com/v1/auth/oidc/callback"
};

const apiPut = vi.fn();
const apiPost = vi.fn();
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async (path: string) => ({
    data:
      path === "/organizations"
        ? {
            organizations: [
              { id: "o1", name: "Studio", role: "owner" },
              { id: "o2", name: "Other", role: "viewer" }
            ]
          }
        : saved
  }),
  apiPut: (path: string, data: object) => apiPut(path, data),
  apiPost: (path: string, data: object) => apiPost(path, data)
}));

beforeEach(async () => {
  setLocale("en");
  apiPut.mockReset().mockResolvedValue({});
  apiPost.mockReset().mockResolvedValue({});
  page = mount(Oidc, { target: document.body });
  await settle();
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("keeps the saved secret while the field is empty", async () => {
  type("allowed-domains", "example.com, studio.example");

  await submit(input("issuer").form!);

  expect(apiPut).toHaveBeenCalledExactlyOnceWith("/server/settings/oidc", {
    issuer: "https://id.example.com",
    client_id: "firmisto",
    client_secret: "",
    button_label: "Acme ID",
    allowed_domains: ["example.com", "studio.example"],
    auto_create: false,
    organization_id: "",
    default_role: "member",
    trust_email: false,
    password_login: true
  });
});

it("offers only the organizations that the administrator manages", () => {
  expect([...input("organization").querySelectorAll("option")].map((option) => option.textContent)).toEqual([
    "—",
    "Studio"
  ]);
});

it("does not save a provider without a name on the button", async () => {
  type("button-label", "");

  await submit(input("issuer").form!);

  expect(apiPut).not.toHaveBeenCalled();
  expect(shown()).toContain("Fill in this field");
});

it("checks the address that is typed and shows what the server has got", async () => {
  apiPost.mockRejectedValue(new ApiError(400, "x", "oidc_unreachable", { error: "404 Not Found" }));
  type("issuer", "https://other.example.com");

  await press("Check the connection");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/server/settings/oidc/test", {
    issuer: "https://other.example.com"
  });
  expect(shown()).toContain("The provider cannot be read. Check the address. 404 Not Found");
});
