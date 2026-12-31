import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { flush, undo } from "@/ui/toast.svelte";
import Emails from "../emails/+page.svelte";
import { settle } from "./answers";
import { button, changes, click, json, reads, reset, server, submit, type } from "./backend";

vi.mock("$app/navigation", () => ({ beforeNavigate: () => {}, goto: vi.fn() }));
vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  fetchWithAuth: (await import("./backend")).fetchWithAuth
}));

let page: ReturnType<typeof mount>;

const text = (name: string, locale: string, custom = false, editable = true) => ({
  name,
  locale,
  subject: name === "base" ? "" : `${name} ${locale}`,
  content: `text of ${name} ${locale} {{.SigningLink}}`,
  custom,
  editable
});
const templates = [
  text("base", "en"),
  text("base", "de"),
  text("invitation", "en", true),
  text("invitation", "de"),
  text("invitation", "ru"),
  text("verify_email", "en", false, false)
];

const cell = (id: string) => document.querySelector<HTMLButtonElement>(`[data-email="${id}"]`)!;
const content = () => document.querySelector("textarea")!;

async function choose(id: string): Promise<void> {
  cell(id).click();
  await settle();
}

beforeEach(async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  server.answer = ({ url }) => json({ data: url.includes("branding") ? { branding: {} } : { templates } });
  page = mount(Emails, { target: document.body });
  await settle();
});

afterEach(async () => {
  await flush();
  unmount(page);
  vi.restoreAllMocks();
  reset();
});

it("has the emails that can be changed, with the own ones marked", () => {
  expect(cell("invitation.en").textContent).toContain("Own");
  expect(cell("invitation.de").textContent).toContain("+");
  expect(cell("verify_email.en")).toBeNull();
});

it("starts a translation from the own English text", async () => {
  await choose("invitation.de");

  expect(content().value).toBe("text of invitation en {{.SigningLink}}");
  expect(document.body.textContent).toContain("Taken from your English text.");
});

it("starts from the built-in text of the language without an own English one", async () => {
  await choose("base.de");

  expect(content().value).toBe("text of base de {{.SigningLink}}");
  expect(document.querySelector('[name="subject"]')).toBeNull();
});

it("warns about an invitation without the link", async () => {
  await choose("invitation.en");
  expect(document.body.textContent).not.toContain("There is no {{.SigningLink}}");
  await type("content", "Hello");

  expect(document.body.textContent).toContain("There is no {{.SigningLink}}");
});

it("inserts a variable at the cursor", async () => {
  await choose("invitation.en");
  await type("content", "ab");
  content().setSelectionRange(1, 1);
  await click("Recipient’s name");

  expect(content().value).toBe("a{{.RecipientName}}b");
});

it("keeps what was typed while another email is open", async () => {
  await choose("invitation.en");
  await type("content", "mine");
  await choose("base.en");
  await choose("invitation.en");

  expect(content().value).toBe("mine");
  expect(cell("invitation.en").getAttribute("aria-label")).toContain("not saved");
});

it("saves an email and tells what the server finds wrong in it", async () => {
  await choose("invitation.ru");
  server.answer = () =>
    json({ data: { error: "line 2: {{.Name}} is not a variable" }, code: "email_template_invalid" }, 400);
  await submit();
  expect(document.querySelector('[role="alert"]')?.textContent).toContain("line 2: {{.Name}} is not a variable");

  server.answer = ({ body }) => json({ data: { template: { ...text("invitation", "ru", true), ...body } } });
  await submit();
  expect(changes.at(-1)).toMatchObject({ method: "PUT", url: "/v1/settings/email/templates/invitation?locale=ru" });
  expect(cell("invitation.ru").textContent).toContain("Own");
});

it("keeps what was typed while the email was being saved", async () => {
  await choose("invitation.ru");
  await type("content", "sent {{.SigningLink}}");
  let answer = (_response: Response): void => {};
  server.answer = () => new Promise<Response>((resolve) => (answer = resolve));
  await submit();
  await type("content", "typed later {{.SigningLink}}");

  answer(json({ data: { template: { ...text("invitation", "ru", true), content: changes[0].body.content } } }));
  await settle();

  expect(content().value).toBe("typed later {{.SigningLink}}");
  expect(cell("invitation.ru").getAttribute("aria-label")).toContain("not saved");
});

it("brings the built-in text back after the time to undo it", async () => {
  await choose("invitation.en");
  await click("Delete");
  expect(cell("invitation.en").disabled).toBe(true);
  undo();
  flushSync();
  expect(cell("invitation.en").disabled).toBe(false);
  expect(changes).toEqual([]);

  await choose("invitation.en");
  expect(button("Delete")).toBeDefined();
  await click("Delete");
  const before = reads.length;
  await flush();
  await settle();
  expect(changes).toEqual([
    { method: "DELETE", url: "/v1/settings/email/templates/invitation?locale=en", body: undefined }
  ]);
  expect(reads.length).toBeGreaterThan(before);
});
