import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { handBackFromProvider } from "@/components/auth/handoff";
import { forgetInvitation, rememberInvitation } from "@/utils/invitation";
import SignIn from "../signin/+page.svelte";

let methods: object;
const signInWithProvider = vi.fn();
let page: ReturnType<typeof mount>;

vi.mock("$app/state", () => ({ page: { url: new URL("https://app.example.com/auth/signin?redirect=/templates") } }));
vi.mock("$app/navigation", () => ({ goto: vi.fn() }));
vi.mock("@/utils/oidc", () => ({ signInWithProvider: (to: string | null) => signInWithProvider(to) }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => ({ data: methods })
}));

async function open(): Promise<void> {
  page = mount(SignIn, { target: document.body });
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

const button = (text: string) => [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text);
const field = (name: string) => document.querySelector(`input[name="${name}"]`);

beforeEach(() => signInWithProvider.mockReset());

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("offers the provider beside the password", async () => {
  methods = { password: true, oidc: { label: "Acme ID" } };
  await open();

  expect(field("password")).not.toBeNull();
  button("Sign in with Acme ID")!.click();
  expect(signInWithProvider).toHaveBeenCalledExactlyOnceWith("/templates");
});

it("has no such button without a provider", async () => {
  methods = { password: true };
  await open();

  expect(document.body.textContent).not.toContain("Sign in with");
});

it("offers the password only to the administrator when it is turned off", async () => {
  methods = { password: false, oidc: { label: "Acme ID" } };
  await open();

  expect(field("password")).toBeNull();
  expect(button("Sign in with Acme ID")).toBeDefined();
  button("Server administrator sign-in")!.click();
  flushSync();
  expect(field("password")).not.toBeNull();
  expect(document.body.textContent).toContain("Only for the server administrator.");
});

const signUp = () => document.querySelector('a[href="/auth/signup"]');

it("offers a new account only on an open server or with an invitation", async () => {
  methods = { password: true };
  await open();
  expect(signUp()).toBeNull();
  unmount(page);
  document.body.innerHTML = "";

  methods = { password: true, registration: true };
  await open();
  expect(signUp()).not.toBeNull();
  unmount(page);
  document.body.innerHTML = "";

  rememberInvitation({ token: "t1", email: "new@example.com" });
  methods = { password: true };
  await open();
  expect(signUp()).not.toBeNull();
  forgetInvitation();
});

it("asks for the code after the way back from the provider", async () => {
  methods = { password: true, oidc: { label: "Acme ID" } };
  handBackFromProvider({ challenge: "pending-1" });
  await open();

  expect(field("code")).not.toBeNull();
  expect(field("password")).toBeNull();
});
