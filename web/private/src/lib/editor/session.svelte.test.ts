import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import { loadTemplate, saveTemplate } from "./api";
import { draftKey, readDraft, writeDraft } from "./drafts";
import type { Form } from "./form";
import { createSession } from "./session.svelte";
import { createEditor } from "./state.svelte";
import { field, form, place } from "./testing";

vi.mock("$app/navigation", () => ({ goto: vi.fn() }));
vi.mock("@/utils/auth", () => ({ sessionIds: () => ({ user: "u1", organization: "o1" }) }));
vi.mock("./api", () => ({ loadTemplate: vi.fn(), saveAsCopy: vi.fn(), saveTemplate: vi.fn() }));

const key = draftKey("o1", "u1", "t1");
const sent = () => form([field("a")]);
/** The same form as the server returns it: every key of a place, coordinates of six digits */
const stored = () => form([field("a", "text", { places: [place({ x: 0.1000001, option_id: "", cells: 0 })] })]);
const template = (content: Form, revision: number) => ({
  id: "t1",
  name: content.title,
  content,
  revision,
  documents: null
});

function open(content: Form, revision = 2) {
  const editor = createEditor(content);
  const pictures = vi.fn();
  return { editor, pictures, session: createSession(template(content, revision), editor, pictures) };
}

beforeEach(() => localStorage.clear());
afterEach(() => void vi.resetAllMocks());

describe("a write whose answer was lost", () => {
  it("is not offered as an unsaved copy, and the copy goes", () => {
    writeDraft(key, sent(), 1);
    expect(open(stored()).session.offer).toBeNull();
    expect(readDraft(key)).toBeNull();
  });

  it("offers a copy that the server does not have", () => {
    writeDraft(key, form([field("b")]), 1);
    expect(open(stored()).session.offer).not.toBeNull();
  });

  it("is no conflict when the server has what was sent", async () => {
    const { editor, session } = open(form(), 1);
    vi.mocked(saveTemplate).mockRejectedValueOnce(new ApiError(409, "changed"));
    vi.mocked(loadTemplate).mockResolvedValueOnce(template(stored(), 2));
    editor.run(() => sent());
    session.autosave.change();
    await expect(session.autosave.flush()).resolves.toBe(true);
    expect(session.autosave.revision).toBe(2);
  });

  it("writes newer changes on top of the one that got through", async () => {
    const { editor, session } = open(form(), 1);
    vi.mocked(saveTemplate)
      .mockRejectedValueOnce(new TypeError("offline"))
      .mockRejectedValueOnce(new ApiError(409, "changed"))
      .mockResolvedValueOnce(3);
    vi.mocked(loadTemplate).mockResolvedValueOnce(template(stored(), 2));
    editor.run(() => sent());
    session.autosave.change();
    await expect(session.autosave.flush()).resolves.toBe(false);
    editor.run(() => form([field("a"), field("b")]));
    session.autosave.change();
    await expect(session.autosave.flush()).resolves.toBe(true);
    expect(vi.mocked(saveTemplate).mock.lastCall?.[2]).toBe(2);
  });

  it("stays a conflict when somebody else has changed the template", async () => {
    const { editor, session } = open(form(), 1);
    vi.mocked(saveTemplate).mockRejectedValueOnce(new ApiError(409, "changed"));
    vi.mocked(loadTemplate).mockResolvedValueOnce(template(form([field("z")]), 2));
    editor.run(() => sent());
    session.autosave.change();
    await expect(session.autosave.flush()).resolves.toBe(false);
    expect(session.autosave.state).toBe("conflict");
  });
});

it("takes the pictures of the version that is opened", async () => {
  const { session, pictures } = open(form());
  const documents = [{ id: "file-p3", preview_images: [] }];
  vi.mocked(loadTemplate).mockResolvedValueOnce({ ...template(form(), 3), documents });
  await session.openNew();
  expect(pictures).toHaveBeenCalledWith(documents);
});
