// The ways to put a field on a page. All of them end in one command with one field and one place.
import { t } from "@/i18n/index.svelte";
import { addFields } from "./commands/fields";
import { DEFAULT_CELLS, newField } from "./commands/factory";
import type { Field, FieldType, Form } from "./form";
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
  function add(field: Field): void {
    editor.run(addFields([field]), { select: [field.id] });
    screen.spoken = t("layout.placed", { name: displayName(field, editor.form) });
  }

  function place(type: FieldType, pageId: string, rect: Rect, keep = false): void {
    const cells = type === "cells" ? { cells: DEFAULT_CELLS } : {};
    add({ ...newField(type, editor.roleId), places: [{ page_id: pageId, ...rect, ...cells }] });
    if (!keep) {
      screen.armed = null;
    }
  }

  /** A field of the usual size with its middle in the point. */
  function drop(type: FieldType, page: PageTarget, point: Point, keep = false): void {
    place(type, page.id, centered(point, sizeOf(editor.form, type, page.ratio)), keep);
  }

  return {
    drop,
    /** A press and release on an empty part of a page: a click or a drawn frame. */
    stroke(page: PageTarget, start: Point, end: Point, keep = false): void {
      const rect = rectBetween(start, end);
      if (!isClick(rect)) {
        const type = screen.armed ?? (rect.w < CHECKBOX_FRAME ? "checkbox" : "text");
        place(type, page.id, clampRect(rect), keep);
      } else if (screen.armed) {
        drop(screen.armed, page, end, keep);
      } else {
        editor.select([]);
      }
    },
    /** A file is not printed on a page, so it needs no place. */
    unplacedFile(): void {
      add(newField("file", editor.roleId));
    }
  };
}

export type Placing = ReturnType<typeof createPlacing>;
