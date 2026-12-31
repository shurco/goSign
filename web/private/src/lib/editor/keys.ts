// What a key press asks of the editor. Types go by the place of the key, so they also work in a
// Russian layout; shortcuts with Ctrl or Cmd go by the letter where the layout has Latin ones, so
// that a German "Z" undoes.
import type { FieldType } from "./form";
import { TYPE_KEYS } from "./types/icons";

export type Action =
  | { kind: "arm"; type: FieldType }
  | { kind: "tab"; by: 1 | -1 }
  | { kind: "move" | "resize"; dx: number; dy: number }
  | { kind: "name" | "settings" | "duplicate" | "selectAll" | "undo" | "redo" | "remove" | "escape" | "help" };

export type Press = Pick<KeyboardEvent, "code" | "key" | "shiftKey" | "altKey" | "ctrlKey" | "metaKey">;

const ARROWS: Record<string, [number, number]> = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1]
};

const BIG_STEP = 10;

function letterOf(press: Press): string {
  return /^[a-z]$/i.test(press.key) ? press.key.toUpperCase() : press.code.replace(/^Key/, "");
}

// Copy, cut and paste are the events of the browser and are not here
function shortcut(press: Press): Action | null {
  switch (letterOf(press)) {
    case "Z":
      return { kind: press.shiftKey ? "redo" : "undo" };
    case "Y":
      return { kind: "redo" };
    case "D":
      return { kind: "duplicate" };
    case "A":
      return { kind: "selectAll" };
    default:
      return null;
  }
}

function arrow(press: Press): Action | null {
  const way = ARROWS[press.key];
  if (!way) {
    return null;
  }
  const step = press.shiftKey ? BIG_STEP : 1;
  return { kind: press.altKey ? "resize" : "move", dx: way[0] * step, dy: way[1] * step };
}

function named(press: Press): Action | null {
  switch (press.key) {
    case "Tab":
      return { kind: "tab", by: press.shiftKey ? -1 : 1 };
    case "Enter":
      return { kind: press.shiftKey ? "settings" : "name" };
    case "Delete":
    case "Backspace":
      return { kind: "remove" };
    case "Escape":
      return { kind: "escape" };
    case "?":
      return { kind: "help" };
    default:
      return null;
  }
}

/** `typing`: the focus is in an input, where the keys write and Ctrl+Z undoes the writing. */
export function actionOf(press: Press, typing: boolean): Action | null {
  if (press.key === "Escape") {
    return { kind: "escape" };
  }
  if (typing) {
    return null;
  }
  if (press.ctrlKey || press.metaKey) {
    return press.altKey ? null : shortcut(press);
  }
  if (press.altKey) {
    return arrow(press);
  }
  const type = Object.entries(TYPE_KEYS).find(([, letter]) => press.code === `Key${letter}`)?.[0] as
    FieldType | undefined;
  return arrow(press) ?? named(press) ?? (type ? { kind: "arm", type } : null);
}

export interface Open {
  help: boolean;
  settings: boolean;
  armed: boolean;
  selection: boolean;
}

/** Escape closes one thing at a time: the menu, the settings, the type, the selection. */
export function escapeStep(open: Open): keyof Open | null {
  return (["help", "settings", "armed", "selection"] as const).find((key) => open[key]) ?? null;
}
