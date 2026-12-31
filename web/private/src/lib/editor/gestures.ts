// What a move or a resize makes of the places it has started with.
import { CELL_LIMIT, type PlaceChange, type PlaceRef } from "./commands/places";
import type { Form, Place } from "./form";
import { boundsOf, clampRect, MIN_FRAME, snap, type Point, type Rect, type Snapped } from "./geometry";

export interface Grab extends PlaceRef {
  origin: Place;
}

export interface Preview {
  changes: PlaceChange[];
  guides: Snapped["guides"] & { pageId: string };
}

/** The places that a drag of one place takes: its own and those of the other selected fields on the page. */
export function grabbed(form: Form, selection: readonly string[], ref: PlaceRef): Grab[] {
  const own = form.fields.find((field) => field.id === ref.fieldId)!.places[ref.index];
  const others = form.fields
    .filter((field) => field.id !== ref.fieldId && selection.includes(field.id))
    .flatMap((field) => field.places.map((origin, index) => ({ fieldId: field.id, index, origin })))
    .filter((grab) => grab.origin.page_id === own.page_id);
  return [{ ...ref, origin: own }, ...(selection.includes(ref.fieldId) ? others : [])];
}

/** The places on a page that do not move: the ones to line up with. */
export function standing(form: Form, pageId: string, grabs: readonly PlaceRef[]): Rect[] {
  return form.fields.flatMap((field) =>
    field.places.filter(
      (place, index) =>
        place.page_id === pageId && !grabs.some((grab) => grab.fieldId === field.id && grab.index === index)
    )
  );
}

interface Target {
  pageId: string;
  others: Rect[];
  /** Size of the page on the screen. Without it nothing snaps. */
  size: { width: number; height: number } | null;
}

/** The group moves as one and stops at the edge of the page as one. */
export function moved(grabs: readonly Grab[], delta: Point, target: Target): Preview {
  const bounds = boundsOf(grabs.map((grab) => grab.origin));
  const shifted = { ...bounds, x: bounds.x + delta.x, y: bounds.y + delta.y };
  const snapped = target.size ? snap(shifted, target.others, target.size) : { rect: shifted, guides: {} };
  const end = clampRect(snapped.rect);
  return {
    changes: grabs.map(({ fieldId, index, origin }) => ({
      fieldId,
      index,
      place: {
        ...origin,
        page_id: target.pageId,
        ...clampRect({ x: origin.x + end.x - bounds.x, y: origin.y + end.y - bounds.y, w: origin.w, h: origin.h })
      }
    })),
    guides: { ...snapped.guides, pageId: target.pageId }
  };
}

/** The bottom right corner follows the pointer and stays on the page. */
export function resized({ fieldId, index, origin }: Grab, delta: Point): Preview {
  const w = Math.min(Math.max(origin.w + delta.x, MIN_FRAME.w), 1 - origin.x);
  const h = Math.min(Math.max(origin.h + delta.y, MIN_FRAME.h), 1 - origin.y);
  const rect = clampRect({ x: origin.x, y: origin.y, w, h });
  return { changes: [{ fieldId, index, place: { ...origin, ...rect } }], guides: { pageId: origin.page_id } };
}

/**
 * The number of equal cells when the right line of the first one is dragged to `x`. Null at the left
 * of the field, where there is no width for a cell.
 */
export function cellsAt(place: Place, x: number): number | null {
  const width = x - place.x;
  return width > 0 ? Math.min(CELL_LIMIT, Math.max(1, Math.round(place.w / width))) : null;
}

/** All places of a field with this number of cells. */
export function recelled(fieldId: string, places: readonly Place[], cells: number, pageId: string): Preview {
  return {
    changes: places.map((place, index) => ({ fieldId, index, place: { ...place, cells } })),
    guides: { pageId }
  };
}
