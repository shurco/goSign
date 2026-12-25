import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import ApiKeys from "../api-keys/+page.svelte";
import EmailTemplates from "../email/templates/+page.svelte";
import Webhooks from "../webhooks/+page.svelte";

// jsdom has no Web Animations, which the transitions of the modals use. These end at once: a closed
// modal leaves the page only when its transition has ended.
Element.prototype.animate = () => {
  const animation = { cancel: () => {}, onfinish: () => {} };
  queueMicrotask(() => animation.onfinish());
  return animation as unknown as Animation;
};

/** The server: what it answers, and what it was asked to change. */
let answer: (method: string) => Response;
const changes: { method: string; url: string; body: unknown }[] = [];

vi.mock("@/utils/auth", () => ({
  fetchWithAuth: async (url: string, { method, body }: RequestInit) => {
    if (method !== "GET") {
      changes.push({ method: method!, url, body: body ? JSON.parse(body as string) : undefined });
    }
    return answer(method!);
  }
}));

const json = (body: object, status = 200): Response => new Response(JSON.stringify(body), { status });

const alert = vi.fn();
let page: Record<string, never>;
let openModal: { value: (() => void) | null };

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function open(Page: typeof ApiKeys): Promise<void> {
  openModal = { value: null };
  const context = new Map([
    ["apiKeyModalTrigger", openModal],
    ["webhookModalTrigger", openModal]
  ]);
  page = mount(Page, { target: document.body, context });
  await settle();
}

async function click(text: string): Promise<void> {
  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!.click();
  await settle();
}

async function type(selector: string, value: string): Promise<void> {
  const input = document.querySelector<HTMLInputElement>(selector)!;
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  await settle();
}

beforeEach(() => {
  changes.length = 0;
  alert.mockClear();
  vi.stubGlobal("alert", alert);
  vi.stubGlobal("confirm", () => true);
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
});

describe.each([
  ["webhooks", Webhooks, "No webhooks"],
  ["API keys", ApiKeys, "No API keys"],
  ["email templates", EmailTemplates, "No email templates"]
])("%s", (_name, Page, empty) => {
  it("tells why the list is not there", async () => {
    answer = () => json({ message: "Your role does not allow this", code: "forbidden" }, 403);
    await open(Page);

    expect(document.querySelector('[role="alert"]')?.textContent).toContain("You do not have permission to do this.");
    expect(document.body.textContent).not.toContain(empty);
    unmount(page);

    answer = () => json({ message: "Internal server error", code: "internal" }, 500);
    await open(Page);
    expect(document.querySelector('[role="alert"]')?.textContent).toContain("Failed to load the data.");
    unmount(page);

    answer = () => json({ data: [] });
    await open(Page);
    expect(document.querySelector('[role="alert"]')).toBeNull();
    expect(document.body.textContent).toContain(empty);
  });
});

it("deletes a webhook", async () => {
  answer = () => json({ data: { items: [{ id: "w1", url: "https://example.com/hook", events: [], enabled: true }] } });
  await open(Webhooks);
  answer = (method) => (method === "DELETE" ? new Response(null, { status: 204 }) : json({ data: { items: [] } }));
  await click("Delete");

  expect(changes).toEqual([{ method: "DELETE", url: "/v1/settings/webhooks/w1", body: undefined }]);
  expect(alert).not.toHaveBeenCalled();
  expect(document.body.textContent).not.toContain("https://example.com/hook");
});

it("tells that the address of a webhook is not allowed", async () => {
  answer = () => json({ data: { items: [] } });
  await open(Webhooks);
  openModal.value!();
  await settle();
  await type('input[type="text"]', "http://10.0.0.5/hook");

  answer = () => json({ message: "forbidden address", code: "webhook_url_forbidden" }, 400);
  await click("Submit");
  expect(alert).toHaveBeenLastCalledWith(expect.stringContaining("This address is not allowed."));

  answer = () => json({ message: "Internal server error", code: "internal" }, 500);
  await click("Submit");
  expect(alert).toHaveBeenLastCalledWith("Failed to save webhook");
});

it("shows the secret that the server has made for a webhook once", async () => {
  answer = () => json({ data: { items: [] } });
  await open(Webhooks);
  openModal.value!();
  await settle();
  await type('input[type="text"]', "https://example.com/hook");
  answer = (method) => json({ data: method === "POST" ? { id: "w1", secret: "made" } : { items: [] } }, 201);
  await click("Submit");
  expect(document.querySelector('[role="alert"]')?.textContent).toContain("made");
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" })); // too easy for the only look at it
  await settle();
  expect(document.body.textContent).toContain("made");

  await click("Close");
  expect(changes).toHaveLength(1);
  expect(document.body.textContent).not.toContain("made");
  openModal.value!();
  await settle();
  expect(document.querySelector('input[type="text"]')).not.toBeNull();
  expect(document.body.textContent).not.toContain("made");
});

it("closes the form of a webhook whose secret the person has chosen", async () => {
  answer = () => json({ data: { items: [] } });
  await open(Webhooks);
  openModal.value!();
  await settle();
  await type('input[placeholder="https://example.com/webhook"]', "https://example.com/hook");
  await type('input[placeholder="Optional"]', "mine");
  answer = (method) => json({ data: method === "POST" ? { id: "w1", secret: "mine" } : { items: [] } }, 201);
  await click("Submit");
  expect(changes[0].body).toMatchObject({ url: "https://example.com/hook", secret: "mine" });
  expect(document.querySelector('input[type="text"]')).toBeNull();
});

it("creates an API key that works until the end of the chosen day, and deletes it", async () => {
  answer = () => json({ data: [] });
  await open(ApiKeys);
  openModal.value!();
  await settle();
  await type('input[type="text"]', "CI");
  await type('input[type="date"]', "2027-01-31");
  answer = (method) =>
    json({ data: method === "POST" ? { key: "secret" } : [{ id: "k1", name: "CI", enabled: true }] });
  await click("Submit");

  expect(changes).toEqual([
    {
      method: "POST",
      url: "/v1/settings/api",
      body: { name: "CI", expires_at: new Date(2027, 0, 31, 23, 59, 59).getTime() / 1000 }
    }
  ]);
  expect(alert).not.toHaveBeenCalled();
  expect(document.body.textContent).toContain("secret");

  answer = () => json({ data: [], message: "deleted" });
  await click("Delete");
  expect(changes.at(-1)).toMatchObject({ method: "DELETE", url: "/v1/settings/api/k1" });
  expect(document.body.textContent).toContain("No API keys");
});

it("creates an API key without an end", async () => {
  answer = (method) => json({ data: method === "POST" ? { key: "secret" } : [] });
  await open(ApiKeys);
  openModal.value!();
  await settle();
  await type('input[type="text"]', "CI");
  await click("Submit");

  expect(changes[0].body).toEqual({ name: "CI" });
});

describe("the emails of the organization", () => {
  const text = (name: string, locale: string, custom = false, editable = true): object => ({
    name,
    locale,
    subject: name === "base" ? undefined : `${name} ${locale}`,
    content: `text of ${name} ${locale}`,
    custom,
    editable,
    updated_at: custom ? "2026-12-25T00:00:00Z" : undefined
  });
  const templates = [
    text("base", "en"),
    text("base", "ru"),
    text("invitation", "en", true),
    text("invitation", "ru"),
    text("verify_email", "en", false, false)
  ];
  const content = (): HTMLTextAreaElement => document.querySelector("textarea")!;
  const subject = (): HTMLInputElement | null =>
    document.querySelector('input[placeholder="Email subject (optional)"]');
  const press = async (title: string, row: number): Promise<void> => {
    document.querySelectorAll<HTMLButtonElement>(`button[title="${title}"]`)[row].click();
    await settle();
  };

  beforeEach(async () => {
    answer = () => json({ data: { templates } });
    await open(EmailTemplates);
  });

  it("shows those of one language that can be changed", async () => {
    expect(document.querySelectorAll("tbody tr")).toHaveLength(2);
    expect(document.body.textContent).toContain("invitation en");
    expect(document.body.textContent).not.toContain("verify_email");
    expect(document.body.textContent).not.toContain("Invalid Date");
    expect(document.querySelectorAll('button[title="Restore the built-in text"]')).toHaveLength(1);

    await click("Русский");
    expect(document.body.textContent).toContain("invitation ru");
    expect(document.querySelectorAll('button[title="Restore the built-in text"]')).toHaveLength(0);
  });

  it("replaces one in the language that is chosen in the form", async () => {
    await press("Edit", 1);
    expect(content().value).toBe("text of invitation en");
    [...document.querySelectorAll("button")].findLast((b) => b.textContent?.trim() === "Русский")!.click();
    await settle();
    expect(content().value).toBe("text of invitation ru");
    expect(subject()!.value).toBe("invitation ru");
    await type("textarea", "new text");

    answer = () => json({ message: "line 2: {{.Name}} is not a variable", code: "email_template_invalid" }, 400);
    await click("Submit");
    expect(alert).toHaveBeenLastCalledWith(expect.stringContaining("line 2: {{.Name}} is not a variable"));
    expect(content().value).toBe("new text");
    answer = () => json({ message: "Internal server error", code: "internal" }, 500);
    await click("Submit");
    expect(alert).toHaveBeenLastCalledWith("Failed to save template");

    answer = () => json({ data: { templates } });
    await click("Submit");
    expect(changes.at(-1)).toEqual({
      method: "PUT",
      url: "/v1/settings/email/templates/invitation?locale=ru",
      body: { subject: "invitation ru", content: "new text" }
    });
    expect(document.querySelector("textarea")).toBeNull();
  });

  it("has no subject for the frame", async () => {
    await press("Edit", 0);
    expect(content().value).toBe("text of base en");
    expect(subject()).toBeNull();
  });

  it("restores the built-in text", async () => {
    await press("Restore the built-in text", 0);
    expect(changes).toEqual([
      { method: "DELETE", url: "/v1/settings/email/templates/invitation?locale=en", body: undefined }
    ]);
    expect(alert).not.toHaveBeenCalled();
  });
});
