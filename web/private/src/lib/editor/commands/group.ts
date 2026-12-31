// Commands over several fields at once. Each page is lined up on its own.
import type { Field, Form, Place } from "../form";
import { boundsOf, clampRect, type Rect } from "../geometry";
import { mapFields, type Command } from "./fields";

export type Edge = "left" | "right" | "top" | "bottom";

function arrange(ids: readonly string[], change: (place: Place, all: Rect[], first: Rect) => Partial<Rect>): Command {
  return (form: Form) => {
    const chosen = ids.flatMap((id) => form.fields.find((field) => field.id === id)?.places ?? []);
    return mapFields(form, (field: Field) => {
      if (!ids.includes(field.id)) {
        return field;
      }
      const places = field.places.map((place) => {
        const all = chosen.filter((other) => other.page_id === place.page_id);
        return { ...place, ...clampRect({ ...place, ...change(place, all, all[0]) }) };
      });
      return { ...field, places };
    });
  };
}

export const alignFields = (ids: readonly string[], edge: Edge): Command =>
  arrange(ids, (place, all) => {
    const bounds = boundsOf(all);
    const to = {
      left: { x: bounds.x },
      right: { x: bounds.x + bounds.w - place.w },
      top: { y: bounds.y },
      bottom: { y: bounds.y + bounds.h - place.h }
    };
    return to[edge];
  });

/** The size of the field that was selected first. */
export const equalizeFields = (ids: readonly string[], side: "w" | "h"): Command =>
  arrange(ids, (_, __, first) => ({ [side]: first[side] }));
