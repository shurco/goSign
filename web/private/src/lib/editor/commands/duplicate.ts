// Copies of fields. A condition inside of the group leads to the copy, one that leaves it keeps
// its field.
import type { Field, Form, Place } from "../form";
import { boundsOf, clampRect } from "../geometry";
import { copyName } from "../naming";
import { canBeUnplaced, newId } from "./factory";

/** How far a copy stands from the field that it would cover. */
const SHIFT = 0.02;

function retarget(field: Field, ids: ReadonlyMap<string, string>): Field["rules"] {
  return field.rules.map((rule) => ({
    ...rule,
    when: rule.when.map((c) => ({ ...c, field_id: ids.get(c.field_id) ?? c.field_id }))
  }));
}

function sameSpot(a: Place, b: Place): boolean {
  return a.page_id === b.page_id && a.x === b.x && a.y === b.y;
}

/** The places of a field on several pages would lie in a stack on one page: one of them stays. */
function withoutStack(places: Place[]): Place[] {
  const spot = ({ x, y, w, h, option_id }: Place) => [x, y, w, h, option_id].join();
  return [...new Map(places.map((place) => [spot(place), place])).values()];
}

/** The copies move together until no place of theirs lies on a place of the form. */
function freeShift(places: Place[], taken: Place[]): number {
  if (!places.length) {
    return 0;
  }
  const bounds = boundsOf(places);
  const room = Math.min(1 - bounds.x - bounds.w, 1 - bounds.y - bounds.h);
  let shift = 0;
  while (places.some((p) => taken.some((t) => sameSpot({ ...p, x: p.x + shift, y: p.y + shift }, t)))) {
    if (shift + SHIFT > room) {
      break;
    }
    shift += SHIFT;
  }
  return shift;
}

export interface CopyTarget {
  /** All places of the copies go to this page. Without it they stay on their pages. */
  pageId?: string;
  /** The signer for a copy whose own signer this form does not have */
  roleId: string;
}

/** Copies of `sources` that the form does not have yet. */
export function copiesOf(form: Form, sources: readonly Field[], target: CopyTarget): Field[] {
  const known = new Set(form.fields.map((field) => field.id));
  const pages = new Set(form.pages.map((page) => page.id));
  const onTarget = (places: Place[]) => {
    const { pageId } = target;
    return pageId === undefined ? places : withoutStack(places.map((place) => ({ ...place, page_id: pageId })));
  };
  const moved = sources
    .map((field) => ({ ...field, places: onTarget(field.places).filter((place) => pages.has(place.page_id)) }))
    // In a template without pages there is no place for a signature, so none is pasted
    .filter((field) => field.places.length || canBeUnplaced(field.type));
  const ids = new Map(moved.map((field) => [field.id, newId()]));
  const shift = freeShift(
    moved.flatMap((field) => field.places),
    form.fields.flatMap((field) => field.places)
  );
  return moved.map((field) => ({
    ...field,
    id: ids.get(field.id)!,
    // A field that was cut out keeps its name
    name: form.fields.some((other) => other.name === field.name) ? copyName(field.name) : field.name,
    // A program finds one field by it: a copy is another one
    external_name: form.fields.some((other) => other.external_name === field.external_name)
      ? undefined
      : field.external_name,
    role_id: form.roles.some((role) => role.id === field.role_id) ? field.role_id : target.roleId,
    options: field.options.map((option) => ({ ...option })),
    places: field.places.map((place) => ({
      ...place,
      ...clampRect({ ...place, x: place.x + shift, y: place.y + shift })
    })),
    // A condition about a field of another template cannot hold here
    rules: retarget(field, ids)
      .map((rule) => ({
        ...rule,
        when: rule.when.filter((c) => known.has(c.field_id) || [...ids.values()].includes(c.field_id))
      }))
      .filter((rule) => rule.when.length)
  }));
}
