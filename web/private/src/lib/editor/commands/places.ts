// Commands over the places of fields on the pages.
import type { Field, Form, Place } from "../form";
import { clampRect, defaultSize } from "../geometry";
import { canBeUnplaced } from "./factory";
import { mapFields, updateField, type Command } from "./fields";

export const PLACE_LIMIT = 500;
export const CELL_LIMIT = 40;

/** A place on the form: a field and the index in its places. */
export interface PlaceRef {
  fieldId: string;
  index: number;
}

/** The place of the field that was pressed last, its first one without such a press. */
export const pressedIndex = (field: Field, pressed: PlaceRef | null): number =>
  pressed?.fieldId === field.id && field.places[pressed.index] ? pressed.index : 0;

export interface PlaceChange extends PlaceRef {
  place: Place;
}

export const setPlaces =
  (changes: readonly PlaceChange[]): Command =>
  (form) =>
    mapFields(form, (field) => {
      const own = changes.filter((change) => change.fieldId === field.id);
      if (!own.length) {
        return field;
      }
      const places = [...field.places];
      for (const { index, place } of own) {
        places[index] = place;
      }
      return { ...field, places };
    });

function withField(fieldId: string, change: (form: Form, field: Field) => Form): Command {
  return (form) => {
    const field = form.fields.find((candidate) => candidate.id === fieldId);
    return field ? change(form, field) : form;
  };
}

export const addPlaces = (fieldId: string, added: Place[]): Command =>
  withField(fieldId, (form, field) =>
    added.length ? updateField(fieldId, { places: [...field.places, ...added].slice(0, PLACE_LIMIT) })(form) : form
  );

/** The only place of a signature, initials or a stamp stays: such a field is removed as a whole. */
export const canLosePlace = (field: Field): boolean => canBeUnplaced(field.type) || field.places.length > 1;

export const removePlace = (fieldId: string, index: number): Command =>
  withField(fieldId, (form, field) =>
    canLosePlace(field) ? updateField(fieldId, { places: field.places.filter((_, i) => i !== index) })(form) : form
  );

/** Repeats the first place on every page where the field does not stand yet. */
export const placeOnAllPages = (fieldId: string): Command =>
  withField(fieldId, (form, field) => {
    const [first] = field.places;
    const taken = new Set(field.places.map((place) => place.page_id));
    const added = first ? form.pages.filter((page) => !taken.has(page.id)) : [];
    return addPlaces(
      fieldId,
      added.map((page) => ({ ...first, page_id: page.id }))
    )(form);
  });

/** Gives every option a mark of its own, one under another, where the list of them stood. */
export const placePerOption = (fieldId: string, ratio: number): Command =>
  withField(fieldId, (form, field) => {
    const [first] = field.places;
    if (!first) {
      return form;
    }
    const size = defaultSize("checkbox", ratio);
    const places = field.options.map((option, index) => ({
      page_id: first.page_id,
      ...clampRect({ x: first.x, y: first.y + index * size.h * 1.3, ...size }),
      option_id: option.id
    }));
    return updateField(fieldId, { places })(form);
  });

/** One place with the whole list, where the first mark stood. */
export const placeAsList = (fieldId: string, ratio: number): Command =>
  withField(fieldId, (form, field) => {
    const [first] = field.places;
    const size = defaultSize(field.type, ratio);
    const places = first ? [{ page_id: first.page_id, ...clampRect({ x: first.x, y: first.y, ...size }) }] : [];
    return updateField(fieldId, { places })(form);
  });

export const setCells = (fieldId: string, cells: number): Command =>
  withField(fieldId, (form, field) =>
    updateField(fieldId, { places: field.places.map((place) => ({ ...place, cells })) })(form)
  );
