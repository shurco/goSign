// One press of a pointer on the pages, from the press to the release.
import { setCells, setPlaces, type PlaceRef } from "./commands/places";
import { overlaps, rectBetween, toFraction, type Point, type Rect } from "./geometry";
import { cellsAt, grabbed, moved, recelled, resized, standing, type Grab } from "./gestures";
import type { ValueEdit } from "./inline";
import type { PageTarget, Placing } from "./placing";
import type { Screen } from "./screen.svelte";
import type { Editor } from "./state.svelte";

const DRAG_PX = 3;
const TAP_PX = 10;

export interface Context {
  editor: Editor;
  screen: Screen;
  placing: Placing;
  values: ValueEdit;
  ratio: (pageId: string) => number;
}

export interface Press {
  move(event: PointerEvent): void;
  end(event: PointerEvent): void;
}

export function pageElement(node: EventTarget | null): HTMLElement | null {
  return (node as Element | null)?.closest?.<HTMLElement>("[data-page]") ?? null;
}

export function targetOf(context: Context, page: HTMLElement): PageTarget {
  return { id: page.dataset.page!, ratio: context.ratio(page.dataset.page!) };
}

const pointOf = (event: MouseEvent, page: HTMLElement) =>
  toFraction({ x: event.clientX, y: event.clientY }, page.getBoundingClientRect());

const travelled = (from: Point, event: PointerEvent) => Math.hypot(event.clientX - from.x, event.clientY - from.y);

/** Adds the fields that the frame touches to the selection. */
function selectIn({ editor }: Context, pageId: string, frame: Rect): void {
  const touched = editor.form.fields
    .filter((field) => field.places.some((place) => place.page_id === pageId && overlaps(place, frame)))
    .map((field) => field.id);
  editor.select([...new Set([...editor.selection, ...touched])]);
}

/**
 * A press on an empty part of a page. A finger scrolls there, so it only taps: it places the chosen
 * type and nothing without one. In a narrow window everything only taps.
 */
function pagePress(context: Context, down: PointerEvent, page: HTMLElement): Press {
  const { screen, placing } = context;
  const start = pointOf(down, page);
  const from = { x: down.clientX, y: down.clientY };
  const touch = down.pointerType === "touch" || screen.narrow;
  return {
    move(event) {
      if (!touch) {
        screen.frame = { pageId: page.dataset.page!, rect: rectBetween(start, pointOf(event, page)) };
      }
    },
    end(event) {
      if (event.shiftKey && !screen.armed && !touch) {
        selectIn(context, page.dataset.page!, rectBetween(start, pointOf(event, page)));
      } else if (!touch) {
        placing.stroke(targetOf(context, page), start, pointOf(event, page), event.shiftKey);
      } else if (travelled(from, event) < TAP_PX) {
        const point = pointOf(event, page);
        placing.stroke(targetOf(context, page), point, point, false, true);
      }
    }
  };
}

/** With a type chosen, a drag that begins on a field draws its frame all the same; a click selects. */
function drawOver(context: Context, down: PointerEvent, page: HTMLElement, ref: PlaceRef): Press {
  const draw = pagePress(context, down, page);
  const from = { x: down.clientX, y: down.clientY };
  let dragging = false;
  return {
    move(event) {
      dragging ||= travelled(from, event) >= DRAG_PX;
      if (dragging) {
        draw.move(event);
      }
    },
    end(event) {
      if (dragging) {
        draw.end(event);
      } else {
        context.screen.pressed = ref;
        context.editor.select([ref.fieldId]);
      }
    }
  };
}

/** A move of the grabbed places or a resize of one of them. Nothing changes before the release. */
function dragPress(context: Context, down: PointerEvent, grabs: Grab[], resize: boolean, tap?: () => void): Press {
  const { editor, screen } = context;
  const from = { x: down.clientX, y: down.clientY };
  const home = pageElement(down.target)!;
  const start = pointOf(down, home);
  // A finger is less steady than a mouse
  const threshold = down.pointerType === "touch" ? TAP_PX : DRAG_PX;
  let dragging = false;

  function update(event: PointerEvent): void {
    const under = document.elementsFromPoint(event.clientX, event.clientY).map(pageElement).find(Boolean);
    const page = resize ? home : (under ?? home);
    const point = pointOf(event, page);
    const delta = { x: point.x - start.x, y: point.y - start.y };
    const pageId = page.dataset.page!;
    const size = event.altKey ? null : page.getBoundingClientRect();
    screen.preview = resize
      ? resized(grabs[0], delta)
      : moved(grabs, delta, { pageId, others: standing(editor.form, pageId, grabs), size });
  }

  return {
    move(event) {
      dragging ||= travelled(from, event) >= threshold;
      if (dragging) {
        update(event);
      }
    },
    end() {
      if (screen.preview) {
        editor.run(setPlaces(screen.preview.changes));
      } else if (grabs.length > 1 && !resize) {
        editor.select([grabs[0].fieldId]); // a click on one field of a group
      }
      if (!dragging) {
        tap?.();
      }
    }
  };
}

/** A drag of the line of the first cell: the cells are redrawn, the field stays as it is. */
function cellsPress({ editor, screen }: Context, down: PointerEvent, ref: PlaceRef): Press {
  const { places } = editor.form.fields.find((field) => field.id === ref.fieldId)!;
  const own = places[ref.index];
  const from = { x: down.clientX, y: down.clientY };
  const page = pageElement(down.target)!;
  let cells = own.cells;
  let dragging = false;
  return {
    move(event) {
      dragging ||= travelled(from, event) >= DRAG_PX;
      const next = dragging ? cellsAt(own, pointOf(event, page).x) : null;
      if (next !== null) {
        cells = next;
        screen.preview = recelled(ref.fieldId, places, next, own.page_id);
      }
    },
    end() {
      if (cells !== own.cells) {
        editor.run(setCells(ref.fieldId, cells!));
      }
    }
  };
}

function fieldPress(context: Context, down: PointerEvent, ref: PlaceRef): Press | null {
  const { editor, screen } = context;
  /** On a phone a tap on a field opens what can be changed there, a move does not. */
  const open = () => screen.narrow && (screen.settings = ref.fieldId);
  const selected = editor.selection.includes(ref.fieldId);
  const sole = editor.selection.join() === ref.fieldId;
  if (down.shiftKey) {
    const others = editor.selection.filter((id) => id !== ref.fieldId);
    editor.select(selected ? others : [...others, ref.fieldId]);
    return null;
  }
  // A finger scrolls over a field that is not selected yet, and a tap selects it
  if (down.pointerType === "touch" && !selected) {
    const from = { x: down.clientX, y: down.clientY };
    return {
      move: () => {},
      end(event) {
        if (travelled(from, event) < TAP_PX) {
          screen.pressed = ref;
          editor.select([ref.fieldId]);
          open();
        }
      }
    };
  }
  const node = down.target as Element;
  const handle = node.closest("[data-resize], [data-cells]");
  if (screen.armed && !handle && down.pointerType !== "touch" && !screen.narrow) {
    return drawOver(context, down, pageElement(node)!, ref);
  }
  screen.pressed = ref;
  if (!selected) {
    editor.select([ref.fieldId]);
  }
  if (node.closest("[data-cells]")) {
    return cellsPress(context, down, ref);
  }
  const resize = !!node.closest("[data-resize]");
  const tap = () => {
    open();
    if (sole) {
      context.values.tap(ref, down.pointerType === "touch");
    }
  };
  return dragPress(context, down, grabbed(editor.form, editor.selection, ref), resize, resize ? undefined : tap);
}

/** What a press on the pages starts, null for a press that is not about them. */
export function startPress(context: Context, down: PointerEvent): Press | null {
  const node = down.target as Element;
  const page = pageElement(node);
  if (!page || node.closest("[data-bar], button, input, select")) {
    return null;
  }
  const box = node.closest<HTMLElement>("[data-field]");
  if (!box) {
    return pagePress(context, down, page);
  }
  const ref = { fieldId: box.dataset.field!, index: Number(box.dataset.place) };
  return fieldPress(context, down, ref);
}
