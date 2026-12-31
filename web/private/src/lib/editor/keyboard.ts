// Carries out what the keys and the clipboard ask for.
import { tick } from "svelte";
import { t } from "@/i18n/index.svelte";
import { duplicate, removeSelected, requestRemoval } from "./actions";
import { readFields, writeFields } from "./clipboard";
import { copiesOf } from "./commands/duplicate";
import { addFields } from "./commands/fields";
import { setPlaces, type PlaceChange } from "./commands/places";
import type { Field } from "./form";
import { BASE_WIDTH, type Point } from "./geometry";
import { grabbed, moved, resized } from "./gestures";
import { actionOf, escapeStep, type Action } from "./keys";
import type { Context } from "./pointer";
import { visibleMiddle } from "./zoom-view";

const NUDGE_MS = 1000;

const chosenFields = ({ editor }: Context): Field[] =>
  editor.form.fields.filter((field) => editor.selection.includes(field.id));

/** Arrows move or resize the selected fields. 1 px is one pixel of the page at 100 %. */
function nudge(context: Context, kind: "move" | "resize", dx: number, dy: number): boolean {
  const { editor, screen, ratio } = context;
  const changes: PlaceChange[] = chosenFields(context)
    .filter((field) => field.places.length)
    .flatMap((field) => {
      const ref = { fieldId: field.id, index: 0 };
      const page = field.places[0].page_id;
      const delta: Point = { x: dx / BASE_WIDTH, y: dy / (BASE_WIDTH * ratio(page)) };
      const [grab] = grabbed(editor.form, [], ref);
      return kind === "resize"
        ? resized(grab, delta).changes
        : moved([grab], delta, { pageId: page, others: [], size: null }).changes;
    });
  const merge = { key: `${kind}:${editor.selection.join()}`, within: NUDGE_MS };
  if (changes.length && editor.run(setPlaces(changes), { merge })) {
    screen.spoken = t(kind === "move" ? "layout.moved" : "layout.resized");
  }
  return changes.length > 0;
}

/** The next field in the order of questions. Past the last one Tab leaves the page. */
function step({ editor }: Context, by: 1 | -1): boolean {
  const fields = editor.form.fields;
  const at = fields.findIndex((field) => field.id === editor.selection.at(-1));
  const next = at < 0 ? fields.at(by > 0 ? 0 : -1) : fields[at + by];
  if (!next) {
    return false;
  }
  editor.select([next.id]);
  editor.show({ fieldId: next.id });
  void tick().then(() => document.querySelector<HTMLElement>(`[data-field="${next.id}"]`)?.focus());
  return true;
}

function placeInMiddle({ screen, placing, ratio }: Context): boolean {
  const middle = visibleMiddle(document.querySelector<HTMLElement>("[data-canvas]"));
  if (!screen.armed || !middle) {
    return false;
  }
  placing.dropArmed({ id: middle.pageId, ratio: ratio(middle.pageId) }, middle.point);
  return true;
}

function escape({ editor, screen }: Context): boolean {
  const step = escapeStep({
    help: screen.help,
    settings: screen.settings !== null,
    armed: screen.armed !== null,
    selection: editor.selection.length > 0
  });
  if (step === "help") {
    screen.help = false;
  } else if (step === "settings") {
    screen.settings = null;
  } else if (step === "armed") {
    screen.armed = null;
  } else if (step === "selection") {
    editor.select([]);
  }
  return step !== null;
}

function enter(context: Context, kind: "name" | "settings"): boolean {
  const { editor, screen } = context;
  if (kind === "name" && placeInMiddle(context)) {
    return true;
  }
  const [field] = chosenFields(context);
  if (!field) {
    return false;
  }
  if (kind === "settings" || !field.places.length || screen.narrow) {
    screen.settings = editor.selection.length > 1 ? "" : field.id;
  } else {
    screen.nameFocus++;
  }
  return true;
}

function remove({ editor, screen }: Context): boolean {
  const any = editor.selection.length > 0;
  removeSelected(editor, screen);
  return any;
}

function selectPage({ editor, screen }: Context): boolean {
  const onPage = editor.form.fields.filter((field) => field.places.some((p) => p.page_id === screen.currentPage));
  editor.select(onPage.map((field) => field.id));
  return true;
}

/** True if the key has done something, so the browser must not. */
export function perform(context: Context, action: Action): boolean {
  const { editor, screen } = context;
  // A narrow window changes places by the finger only
  if (screen.narrow && ["move", "resize", "duplicate"].includes(action.kind)) {
    return false;
  }
  switch (action.kind) {
    case "arm":
      screen.armed = action.type;
      return true;
    case "move":
    case "resize":
      return nudge(context, action.kind, action.dx, action.dy);
    case "tab":
      return step(context, action.by);
    case "name":
    case "settings":
      return enter(context, action.kind);
    case "undo":
    case "redo":
      editor[action.kind]();
      return true;
    case "duplicate":
      duplicate(editor, editor.selection);
      return true;
    case "selectAll":
      return selectPage(context);
    case "remove":
      return remove(context);
    case "escape":
      return escape(context);
    case "help":
      screen.help = true;
      return true;
  }
}

const TYPING = "input:not([type=checkbox]):not([type=radio]), textarea, select, [contenteditable]";
/** Keys that move between and over fields work only when the focus is on the pages */
const PAGE_KEYS = new Set(["move", "resize", "tab", "remove", "name", "settings"]);

export function onKey(context: Context, event: KeyboardEvent): void {
  const target = event.target as Element;
  if (event.defaultPrevented || target.closest?.("dialog")) {
    return;
  }
  const action = actionOf(event, !!target.closest?.(TYPING));
  if (!action) {
    return;
  }
  const onPages = target === document.body || !!target.closest?.("[data-canvas]");
  // What was chosen with Enter on a button keeps the focus there
  const chooser = `[data-types], [data-arms="${context.screen.armedField}"]`;
  const placing = context.screen.armed && action.kind === "name" && !!target.closest?.(chooser);
  if (PAGE_KEYS.has(action.kind) && !onPages && !placing) {
    return;
  }
  // With nothing selected Tab walks the screen as usual
  if (action.kind === "tab" && target === document.body && !context.editor.selection.length) {
    return;
  }
  if (action.kind === "name" && target.closest("button:not([data-field])") && !placing) {
    return;
  }
  if (perform(context, action)) {
    event.preventDefault();
  }
}

/** Copy, cut and paste events of the browser. Text in inputs is left to the browser. */
export function onClipboard(context: Context, organization: string, event: ClipboardEvent): void {
  const { editor, screen } = context;
  const target = event.target as Element;
  if (!event.clipboardData || target.closest?.(`${TYPING}, dialog`)) {
    return;
  }
  if (event.type === "paste") {
    if (screen.narrow) {
      return;
    }
    const sources = readFields(organization, event.clipboardData.getData("text/plain"));
    const copies = copiesOf(editor.form, sources, { pageId: screen.currentPage, roleId: editor.roleId });
    editor.run(addFields(copies), { select: copies.map((field) => field.id) });
    return;
  }
  const chosen = chosenFields(context);
  if (chosen.length && !window.getSelection()?.toString()) {
    event.preventDefault();
    event.clipboardData.setData("text/plain", writeFields(organization, chosen));
    if (event.type === "cut") {
      requestRemoval(editor, screen, editor.selection);
    }
  }
}
