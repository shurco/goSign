// What the screen shows besides the form. None of it goes to the server.
import type { FieldType, Form } from "./form";
import { BASE_WIDTH, clampZoom, stepZoom, type Zoom } from "./geometry";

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
  /** The type that the next click on a page places */
  armed = $state<FieldType | null>(null);
  /** The field whose settings are open */
  settings = $state<string | null>(null);
  currentPage = $state("");
  removal = $state.raw<Removal | null>(null);
  zoom = $state<Zoom>(storedZoom());
  /** Width of a page that fits the window */
  fitWidth = $state(BASE_WIDTH);
  /** Said by a screen reader */
  spoken = $state("");

  get pageWidth(): number {
    return this.zoom === "fit" ? this.fitWidth : (BASE_WIDTH * this.zoom) / 100;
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
