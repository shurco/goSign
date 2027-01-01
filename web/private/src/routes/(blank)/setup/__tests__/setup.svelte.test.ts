import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { goto } from "$app/navigation";
import Setup from "../+page.svelte";

let requests: ReturnType<typeof vi.fn>;
let answers: Record<string, () => Response>;
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ goto: vi.fn() }));

const json = (body: object, status = 200) => new Response(JSON.stringify(body), { status });
const field = (name: string) => document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
const heading = () => document.querySelector("h1")!.textContent?.trim();

async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

async function open(fragment: string): Promise<void> {
  history.replaceState(null, "", `/setup${fragment}`);
  page = mount(Setup, { target: document.body });
  await settle();
}

async function send(): Promise<void> {
  const values = {
    "first-name": "Ada",
    "last-name": "Admin",
    email: "ada@example.com",
    password: "SecureP@ss1",
    "confirm-password": "SecureP@ss1"
  };
  for (const [name, value] of Object.entries(values)) {
    field(name).value = value;
    field(name).dispatchEvent(new Event("input", { bubbles: true }));
  }
  document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  await settle();
}

beforeEach(() => {
  vi.mocked(goto).mockClear();
  answers = {
    "/v1/auth/setup": () => json({ data: { user_id: "u1" } }),
    "/v1/auth/signin": () => json({ data: { access_token: "a.b.c" } })
  };
  requests = vi.fn(async (url: string) => answers[url]());
  vi.stubGlobal("fetch", requests);
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: vi.fn(), removeItem: vi.fn() });
});

afterEach(() => {
  unmount(page);
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
  document.body.innerHTML = "";
});

it("asks for the link of the log without its token", async () => {
  await open("");

  expect(heading()).toBe("The link from the log is needed");
  expect(document.querySelector("code")?.textContent).toBe("docker compose logs server");
  expect(document.querySelector("form")).toBeNull();
});

it("creates the administrator, signs in and goes to the first steps", async () => {
  await open("#token=abc");
  expect(location.hash).toBe("");
  await send();

  expect(JSON.parse(requests.mock.calls[0][1].body)).toEqual({
    token: "abc",
    email: "ada@example.com",
    password: "SecureP@ss1",
    first_name: "Ada",
    last_name: "Admin"
  });
  expect(goto).toHaveBeenCalledExactlyOnceWith("/start");
});

it("tells that the server has its administrator", async () => {
  answers["/v1/auth/setup"] = () => json({ code: "token_invalid", message: "no" }, 400);
  await open("#token=old");
  await send();

  expect(heading()).toBe("There is an administrator already");
  expect(document.querySelector('a[href="/auth/signin"]')).not.toBeNull();
  expect(goto).not.toHaveBeenCalled();
});

it("leaves to the sign-in page when the sign-in fails", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  answers["/v1/auth/signin"] = () => json({ code: "internal_error", message: "no" }, 500);
  await open("#token=abc");
  await send();

  expect(goto).toHaveBeenCalledExactlyOnceWith("/auth/signin?redirect=/start");
});
