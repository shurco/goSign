// The summary of an import: its counts, taking the found fields away and a file that is added again.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { showLocale, SUPPORTED_LOCALES, te, type Locale } from "@/i18n/index.svelte";
import { removeNow } from "./actions";
import type { UploadedPages } from "./api";
import ImportBand from "./ImportBand.svelte";
import ImportMark from "./ImportMark.svelte";
import { createImportNote, keepImport, type ImportProblem } from "./import-note.svelte";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { field, form, place } from "./testing";

const pdf = (name = "lease.pdf") => new File(["%PDF"], name, { type: "application/pdf", lastModified: 1000 });

const problem: ImportProblem = {
  code: "unknown_type",
  page: 1,
  page_id: "p3",
  text: "{{sgnature}}",
  x: 0.1,
  y: 0.2,
  w: 0.3,
  h: 0.05
};

/** The answer of /pages: a page with one field of a form and one of a tag for a new signer */
function answer(n = 1, patch: Partial<UploadedPages> = {}): UploadedPages {
  const page_id = `p${2 + n}`;
  const found = [`form${n}`, `tag${n}`].map((id) => field(id, "text", { role_id: "", places: [place({ page_id })] }));
  return {
    pages: [{ id: page_id, file_id: `file-${page_id}`, name: "", sha256: "ab" }],
    fields: found,
    field_signers: { [`tag${n}`]: "Client" },
    documents: [],
    import: { form_fields: 1, tag_fields: 1, problems: [problem] },
    ...patch
  };
}

let cleanup: (() => void)[] = [];
afterEach(() => {
  cleanup.forEach((done) => done());
  cleanup = [];
});

function setup(templateId: string, initial = form([field("own")])) {
  const editor = createEditor(initial);
  const screen = new Screen();
  const imports = createImportNote(templateId, editor);
  const target = document.body.appendChild(document.createElement("div"));
  const component = mount(ImportBand, { target, props: { editor, screen, imports } });
  cleanup.push(() => {
    void unmount(component);
    target.remove();
  });
  flushSync();
  const button = (text: string) =>
    [...target.querySelectorAll("button")].find((item) => item.textContent!.trim() === text);
  const press = (text: string) => {
    button(text)!.click();
    flushSync();
  };
  const add = (file: File, added: UploadedPages) => {
    imports.add(file, added);
    flushSync();
  };
  const ids = () => editor.form.fields.map((item) => item.id);
  return { editor, screen, imports, target, button, press, add, ids };
}

describe("import summary", () => {
  it("shows nothing for a file without fields and tags", () => {
    const { target, add } = setup("plain");
    add(pdf(), answer(1, { fields: [], field_signers: undefined, import: undefined }));
    expect(target.textContent!.trim()).toBe("");
  });

  it("counts what the form and the tags have given", () => {
    const { target, add } = setup("counts");
    add(pdf(), answer());
    expect(target.querySelector('[role="status"]')!.textContent).toBe("Found 2 fields: 1 in the PDF form, 1 in tags.");
  });

  it("has the forms of a number in Russian", () => {
    showLocale("ru");
    cleanup.push(() => showLocale("en"));
    const { target, add } = setup("russian");
    add(pdf(), answer(1, { import: { form_fields: 5, tag_fields: 0 } }));
    expect(target.querySelector('[role="status"]')!.textContent).toBe("Нашли 5 полей в форме PDF.");
  });

  it("lists the wrong tags and shows their places", () => {
    const { target, imports, add, press } = setup("problems");
    add(pdf(), answer(1, { fields: [], import: { form_fields: 0, tag_fields: 0, problems: [problem] } }));
    expect(target.querySelector('[role="status"]')!.textContent).toBe("No fields found.");
    expect(target.textContent).not.toContain("Remove found fields");
    press("Problems: 1");
    expect(target.querySelector("code")!.textContent).toBe("{{sgnature}}");
    expect(target.textContent).toContain("There is no field of this type.");
    // The page is the third of the template, whatever its number in the file is
    press("p. 3");
    expect(imports.marked).toMatchObject({ page_id: "p3", x: 0.1 });
    const page = document.body.appendChild(document.createElement("div"));
    const mark = mount(ImportMark, { target: page, props: { problem: imports.marked, pageId: "p3" } });
    flushSync();
    expect(page.querySelector<HTMLElement>(".mark")!.style.left).toBe("10%");
    void unmount(mark);
    page.remove();
  });

  it("goes away with the pages that an undo takes, and when it is closed", () => {
    const { editor, target, add } = setup("gone");
    add(pdf(), answer());
    editor.undo();
    flushSync();
    expect(target.textContent!.trim()).toBe("");
    editor.redo();
    flushSync();
    target.querySelector<HTMLButtonElement>('[aria-label="Close the import summary"]')!.click();
    flushSync();
    expect(target.textContent!.trim()).toBe("");
  });

  it("is there when the editor of a new template opens", () => {
    keepImport("new", pdf(), { form_fields: 2, tag_fields: 0 });
    const { screen, press, ids } = setup("new", form([field("a"), field("b")]));
    press("Remove found fields");
    expect(ids()).toEqual([]);
    expect(screen.removal?.message).toBe("Fields removed: 2");
  });
});

describe("the found fields", () => {
  it("are removed without the other fields and the signers, and undo restores them", () => {
    const { editor, button, press, add, ids } = setup("remove");
    add(pdf(), answer());
    const signers = editor.form.roles;
    expect(signers.map((role) => role.name)).toContain("Client");
    const before = editor.form;
    press("Remove found fields");
    expect(ids()).toEqual(["own"]);
    expect(editor.form.roles).toEqual(signers);
    expect(button("Remove found fields")).toBeUndefined();
    editor.undo();
    flushSync();
    expect(editor.form).toBe(before);
    expect(button("Remove found fields")).toBeDefined();
  });

  it("are not doubled by the same file", () => {
    const { target, add, ids, button } = setup("again");
    add(pdf(), answer(1));
    add(pdf(), answer(2));
    expect(ids()).toEqual(["own", "form1", "tag1"]);
    expect(target.textContent).toContain("No new fields.");
    expect(target.textContent).toContain("The new pages have no fields.");
    expect(button("Remove found fields")).toBeUndefined();
  });

  it("are asked about before they are removed when another field depends on one", () => {
    const when = [{ field_id: "form1", op: "is_not_empty" as const, value: null }];
    const own = field("own", "text", { rules: [{ action: "show", match: "all", when }] });
    const { editor, screen, press, add, ids } = setup("depends", form([own]));
    add(pdf(), answer());
    press("Remove found fields");
    expect(ids()).toEqual(["own", "form1", "tag1"]);
    const asked = screen.confirmRemoval!;
    expect(asked.count).toBe(1);
    // What the dialog of the editor does on its yes
    removeNow(editor, screen, asked.ids, asked.notice);
    expect(ids()).toEqual(["own"]);
    expect(screen.removal?.message).toBe("Fields removed: 2");
  });

  it("come again once they are removed, and with another file", () => {
    const { add, ids, press } = setup("anew");
    add(pdf(), answer(1));
    press("Remove found fields");
    add(pdf(), answer(2));
    expect(ids()).toEqual(["own", "form2", "tag2"]);
    add(pdf("annex.pdf"), answer(3));
    expect(ids()).toEqual(["own", "form2", "tag2", "form3", "tag3"]);
  });

  it("are not doubled by the file that the template was made of", () => {
    keepImport("made", pdf(), { form_fields: 1, tag_fields: 0 });
    const { add, ids } = setup("made", form([field("first")]));
    add(pdf(), answer());
    expect(ids()).toEqual(["first"]);
  });
});

it.each(Object.keys(SUPPORTED_LOCALES) as Locale[])("%s has a text for every code of a wrong tag", (locale) => {
  showLocale(locale);
  cleanup.push(() => showLocale("en"));
  // The codes of pkg/pdf/detect
  const codes = [
    "broken_tag",
    "unknown_type",
    "unknown_parameter",
    "invalid_value",
    "missing_options",
    "unknown_signer",
    "too_many_signers",
    "too_many_fields",
    "outside_page",
    "too_much_text",
    "tilted_tag"
  ];
  expect(codes.filter((code) => !te(`importNote.codes.${code}`))).toEqual([]);
});
