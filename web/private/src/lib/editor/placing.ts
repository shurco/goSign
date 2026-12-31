// The ways to put a field on a page. All of them end in one command with one field and one place.
import { t } from "@/i18n/index.svelte";
import { addFields } from "./commands/fields";
import { addPlaces, pressedIndex } from "./commands/places";
import { DEFAULT_CELLS, newField } from "./commands/factory";
import type { Field, FieldType, Form, Place } from "./form";
import {
  centered,
  CHECKBOX_FRAME,
  clampRect,
  defaultSize,
  isClick,
  rectBetween,
  type Point,
  type Rect
} from "./geometry";
import { displayName } from "./naming";
import type { Screen } from "./screen.svelte";
import type { Editor } from "./state.svelte";

export interface PageTarget {
  id: string;
  /** Height over width */
  ratio: number;
}

/** The size of the last field of the type, the size of the table for the first one. */
export function sizeOf(form: Form, type: FieldType, ratio: number): { w: number; h: number } {
  const last = form.fields.findLast((field) => field.type === type && field.places.length);
  const place = last?.places.at(-1);
  return place ? { w: place.w, h: place.h } : defaultSize(type, ratio);
}

export function createPlacing(editor: Editor, screen: Screen) {
  function announce(field: Field): void {
    screen.spoken = t("layout.placed", { name: displayName(field, editor.form) });
  }

  function add(field: Field): void {
    editor.run(addFields([field]), { select: [field.id] });
    announce(field);
  }

  /** Gives a field that waits for it its place. Nothing if it has got one or is gone. */
  function placeExisting(fieldId: string, spot: Place): void {
    const field = editor.form.fields.find((candidate) => candidate.id === fieldId);
    if (field && !field.places.length) {
      const cells = field.type === "cells" ? { cells: DEFAULT_CELLS } : {};
      editor.run(addPlaces(fieldId, [{ ...spot, ...cells }]), { select: [fieldId] });
      announce(field);
    }
    screen.armed = null;
  }

  function place(type: FieldType, pageId: string, rect: Rect, keep = false, fieldId?: string): void {
    if (fieldId) {
      placeExisting(fieldId, { page_id: pageId, ...rect });
      return;
    }
    const cells = type === "cells" ? { cells: DEFAULT_CELLS } : {};
    add({ ...newField(type, editor.roleId), places: [{ page_id: pageId, ...rect, ...cells }] });
    if (!keep) {
      screen.armed = null;
    }
  }

  /** The size of the selected place if it is of the same type, else the usual one. */
  function newSize(type: FieldType, ratio: number): { w: number; h: number } {
    const chosen = editor.form.fields.find((field) => field.id === editor.selection.join() && field.type === type);
    const own = chosen?.places[pressedIndex(chosen, screen.pressed)];
    return own ? { w: own.w, h: own.h } : sizeOf(editor.form, type, ratio);
  }

  /** A field of that size at the point: a signature stands on it, any other has its middle there. */
  function drop(type: FieldType, page: PageTarget, point: Point, keep = false, fieldId?: string): void {
    const size = newSize(type, page.ratio);
    // One points at the line to sign on, and a box that is high would cover the line above
    const stands = type === "signature" || type === "initials";
    place(type, page.id, centered({ x: point.x, y: point.y - (stands ? size.h / 2 : 0) }, size), keep, fieldId);
  }

  /** The chosen type, or the field that waits for its place, at the point. */
  function dropArmed(page: PageTarget, point: Point, keep = false): void {
    drop(screen.armed!, page, point, keep, screen.armedField);
  }

  /** Many checkboxes are put one after another: with one on a page, a click makes the next. */
  function repeatsCheckbox(): boolean {
    const { form, selection } = editor;
    const alone = selection.length === 1 && form.fields.find((field) => field.id === selection[0])?.type === "checkbox";
    const any = form.fields.some((field) => field.type === "checkbox" && field.places.length);
    return !screen.narrow && any && (!selection.length || alone);
  }

  /** A press without a drag on an empty part of a page. */
  function click(page: PageTarget, point: Point, keep: boolean, finger: boolean): void {
    if (screen.armed) {
      dropArmed(page, point, keep);
    } else if (!finger && repeatsCheckbox()) {
      drop("checkbox", page, point);
    } else {
      editor.select([]);
    }
  }

  return {
    drop,
    dropArmed,
    /** A press and release on an empty part of a page: a click or a drawn frame. */
    stroke(page: PageTarget, start: Point, end: Point, keep = false, finger = false): void {
      const rect = rectBetween(start, end);
      if (!isClick(rect)) {
        const type = screen.armed ?? (rect.w < CHECKBOX_FRAME ? "checkbox" : "text");
        place(type, page.id, clampRect(rect), keep, screen.armedField);
      } else {
        click(page, end, keep, finger);
      }
    },
    /** A field that stands on no page, for example a file, which is not printed. */
    unplaced(type: FieldType): void {
      add(newField(type, editor.roleId));
      screen.armed = null;
    }
  };
}

export type Placing = ReturnType<typeof createPlacing>;
