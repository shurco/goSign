// What the screen shows besides the form. None of it goes to the server.
import type { PlaceRef } from "./commands/places";
import type { Field, FieldType, Form } from "./form";
import { BASE_WIDTH, clampZoom, stepZoom, type Rect, type Zoom } from "./geometry";
import type { Preview } from "./gestures";

const ZOOM_KEY = "editor.zoom";

function storedZoom(): Zoom {
  const stored = Number(localStorage.getItem(ZOOM_KEY));
  return stored ? clampZoom(stored) : "fit";
}

/** A removal that the bar offers to take back while the form is still the one it has left. */
export interface Removal {
  message: string;
  form: Form;
}

export class Screen {
  /** The type that the next click on a page places, and the field without a place that it is for */
  #armed = $state.raw<{ type: FieldType; fieldId?: string } | null>(null);
  /** The field whose settings are open */
  settings = $state<string | null>(null);
  currentPage = $state("");
  removal = $state.raw<Removal | null>(null);
  /** Places of a move or resize that is not finished, and its lines of alignment */
  preview = $state.raw<Preview | null>(null);
  /** The frame that is being drawn */
  frame = $state.raw<{ pageId: string; rect: Rect } | null>(null);
  /** Fields that others depend on and that wait for a yes before they are removed */
  confirmRemoval = $state.raw<{ ids: string[]; count: number; notice?: string } | null>(null);
  /** Goes up to put the cursor into the name of the selected field */
  nameFocus = $state(0);
  /** The place that was pressed or reached last: the bar stands there and its cross takes it */
  pressed = $state.raw<PlaceRef | null>(null);
  /** The place whose value is being typed on the page */
  editing = $state.raw<PlaceRef | null>(null);
  /** The rules are being tried with made up answers */
  trying = $state(false);
  /** The list of keys is open */
  help = $state(false);
  /** A window as narrow as a phone: no bar over a field, no frames drawn */
  narrow = $state(false);
  printing = $state(false);
  zoom = $state<Zoom>(storedZoom());
  /** Width of a page that fits the window */
  fitWidth = $state(BASE_WIDTH);
  /** Said by a screen reader */
  spoken = $state("");

  get armed(): FieldType | null {
    return this.#armed?.type ?? null;
  }

  /** A new field of the type */
  set armed(type: FieldType | null) {
    this.#armed = type ? { type } : null;
  }

  get armedField(): string | undefined {
    return this.#armed?.fieldId;
  }

  /** The next click gives this field its place */
  armFor({ id, type }: Field): void {
    this.#armed = { type, fieldId: id };
  }

  get pageWidth(): number {
    // A sheet of paper, and a phone always shows the whole width
    if (this.printing) {
      return 700;
    }
    return this.zoom === "fit" || this.narrow ? this.fitWidth : (BASE_WIDTH * this.zoom) / 100;
  }

  get percent(): number {
    return Math.round((this.pageWidth / BASE_WIDTH) * 100);
  }

  setZoom(zoom: Zoom): void {
    this.zoom = zoom === "fit" ? zoom : clampZoom(zoom);
    localStorage.setItem(ZOOM_KEY, String(this.zoom));
  }

  stepZoom(direction: 1 | -1): void {
    this.setZoom(stepZoom(this.percent, direction));
  }

  /** Ctrl or Cmd with plus, minus and zero. */
  zoomKey(event: KeyboardEvent): boolean {
    if (!(event.ctrlKey || event.metaKey) || event.altKey) {
      return false;
    }
    if (["Equal", "NumpadAdd"].includes(event.code)) {
      this.stepZoom(1);
    } else if (["Minus", "NumpadSubtract"].includes(event.code)) {
      this.stepZoom(-1);
    } else if (["Digit0", "Numpad0"].includes(event.code)) {
      this.setZoom("fit");
    } else {
      return false;
    }
    return true;
  }
}
