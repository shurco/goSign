// The state of the editor. Every change of the form goes through run(), so neither undo nor saving
// can miss one.
import { namedRoles, nextRole } from "./commands/people";
import type { Command } from "./commands/fields";
import type { Form } from "./form";
import { History, type Merge } from "./history";

/** What has to be shown after undo or redo. `at` tells two requests for the same place apart. */
export interface Reveal {
  fieldId?: string;
  pageId?: string;
  at: number;
}

export interface RunOptions {
  merge?: Merge;
  /** The selection after the change */
  select?: string[];
}

interface Snapshot {
  form: Form;
  selection: string[];
}

/** The first field or page that differs between two forms. */
function changedPlace(from: Form, to: Form): Omit<Reveal, "at"> {
  const before = new Map(from.fields.map((field) => [field.id, field]));
  const field = to.fields.find((candidate) => before.get(candidate.id) !== candidate);
  if (field) {
    return { fieldId: field.id };
  }
  const pages = new Set(from.pages);
  return { pageId: to.pages.find((page, index) => !pages.has(page) || from.pages[index] !== page)?.id };
}

/** A form needs a signer before a field can be placed, and a signer needs a name. */
function withSigners(form: Form): Form {
  const roles = form.roles.length ? namedRoles(form.roles) : [nextRole(form)];
  return roles === form.roles ? form : { ...form, roles };
}

export function createEditor(initial: Form) {
  const start = withSigners(initial);
  let form = $state.raw(start);
  let selection = $state.raw<string[]>([]);
  let chosenRole = $state(start.roles[0].id);
  let reveal = $state.raw<Reveal | null>(null);
  let can = $state.raw({ undo: false, redo: false });
  const history = new History<Snapshot>();
  let reveals = 0;

  const sync = () => (can = { undo: history.canUndo, redo: history.canRedo });

  function select(ids: string[]): void {
    selection = ids;
    const field = form.fields.find((candidate) => candidate.id === ids.at(-1));
    if (field) {
      chosenRole = field.role_id;
    }
  }

  const existing = (ids: string[]) => ids.filter((id) => form.fields.some((field) => field.id === id));

  function run(command: Command, options: RunOptions = {}): boolean {
    const next = command(form);
    if (next === form) {
      return false;
    }
    history.record({ form, selection }, options.merge);
    form = next;
    select(existing(options.select ?? selection));
    sync();
    return true;
  }

  function travel(step: "undo" | "redo"): void {
    const state = history[step]({ form, selection });
    if (!state) {
      return;
    }
    const place = changedPlace(form, state.form);
    form = state.form;
    select(state.selection);
    reveal = { ...place, at: ++reveals };
    sync();
  }

  return {
    get form() {
      return form;
    },
    get selection() {
      return selection;
    },
    /** The signer whose fields are listed and who gets the new ones */
    get roleId() {
      return form.roles.some((role) => role.id === chosenRole) ? chosenRole : form.roles[0].id;
    },
    set roleId(id: string) {
      chosenRole = id;
    },
    get canUndo() {
      return can.undo;
    },
    get canRedo() {
      return can.redo;
    },
    get reveal() {
      return reveal;
    },
    /** Asks the screen to scroll to a field or a page */
    show(place: Omit<Reveal, "at">): void {
      reveal = { ...place, at: ++reveals };
    },
    select,
    run,
    undo: () => travel("undo"),
    redo: () => travel("redo"),
    /** Ends a merged step, for example when an input loses the focus */
    seal: () => history.seal(),
    /** Takes a form from elsewhere. The history does not lead back from it. */
    reset(next: Form): void {
      history.clear();
      form = withSigners(next);
      select(existing(selection));
      sync();
    }
  };
}

export type Editor = ReturnType<typeof createEditor>;
