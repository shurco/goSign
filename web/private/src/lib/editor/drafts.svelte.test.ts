import { beforeEach, expect, it } from "vitest";
import { draftKey, readDraft, removeOwnDraft, writeDraft } from "./drafts";
import { form } from "./testing";

const key = draftKey("o1", "u1", "t1");

beforeEach(() => localStorage.clear());

it("removes after a save only the copy of its own tab", () => {
  writeDraft(key, form(), 1);
  removeOwnDraft(key);
  expect(readDraft(key)).toBeNull();

  localStorage.setItem(key, JSON.stringify({ form: form(), revision: 1, at: 0, tab: "another" }));
  removeOwnDraft(key);
  expect(readDraft(key)).not.toBeNull();
});
