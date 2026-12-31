import { describe, expect, it } from "vitest";
import { createPlacing } from "./placing";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { field, form, place } from "./testing";

const page = { id: "p1", ratio: Math.SQRT2 };
const at = { x: 0.5, y: 0.5 };

function setup() {
  const editor = createEditor(form());
  const screen = new Screen();
  return { editor, screen, placing: createPlacing(editor, screen) };
}

type Setup = ReturnType<typeof setup>;

const ways: [string, (s: Setup) => void][] = [
  ["a type dragged onto the page", ({ placing }) => placing.drop("text", page, at)],
  [
    "a type and a click",
    ({ screen, placing }) => {
      screen.armed = "signature";
      placing.stroke(page, at, at);
    }
  ],
  [
    "a type and a frame",
    ({ screen, placing }) => {
      screen.armed = "date";
      placing.stroke(page, { x: 0.1, y: 0.1 }, { x: 0.4, y: 0.2 });
    }
  ],
  ["a frame without a type", ({ placing }) => placing.stroke(page, { x: 0.1, y: 0.1 }, { x: 0.4, y: 0.2 })],
  [
    "the keyboard",
    ({ screen, placing }) => {
      screen.armed = "number";
      placing.drop(screen.armed, page, at);
    }
  ]
];

describe("placing", () => {
  it.each([
    ["signature", 0.5],
    ["initials", 0.5],
    ["text", 0.5 - 0.028 / 2]
  ] as const)("puts a %s on the line that was clicked: its lower edge or middle there", (type, edge) => {
    const { editor, screen, placing } = setup();
    screen.armed = type;
    placing.stroke(page, at, at);
    const [{ y, h }] = editor.form.fields[0].places;
    expect(type === "text" ? y : y + h).toBeCloseTo(edge);
  });

  it.each(ways)("makes one field with one place: %s", (_, way) => {
    const made = setup();
    way(made);
    expect(made.editor.form.fields).toHaveLength(1);
    expect(made.editor.form.fields[0].places).toHaveLength(1);
    expect(made.editor.selection).toEqual([made.editor.form.fields[0].id]);
    expect(made.screen.armed).toBeNull();
  });

  it("takes a narrow frame for a checkbox and keeps the type with Shift", () => {
    const { editor, screen, placing } = setup();
    placing.stroke(page, { x: 0.1, y: 0.1 }, { x: 0.13, y: 0.13 });
    expect(editor.form.fields[0].type).toBe("checkbox");
    screen.armed = "text";
    placing.stroke(page, at, at, true);
    expect(screen.armed).toBe("text");
  });

  it("only deselects on a click without a type", () => {
    const { editor, placing } = setup();
    placing.stroke(page, at, at);
    expect(editor.form.fields).toEqual([]);
    expect(editor.canUndo).toBe(false);
  });
});

describe("the size of a new field", () => {
  const sized = () =>
    form([
      field("small", "text", { places: [place({ w: 0.1, h: 0.02 })] }),
      field("big", "text", { places: [place({ w: 0.4, h: 0.06 })] }),
      field("box", "checkbox")
    ]);
  const sizeAfter = (selection: string[]) => {
    const { editor, placing } = setup();
    editor.reset(sized());
    editor.select(selection);
    placing.drop("text", page, at);
    const [{ w, h }] = editor.form.fields.at(-1)!.places;
    return { w, h };
  };

  it("is that of the selected field of the type", () => {
    expect(sizeAfter(["small"])).toEqual({ w: 0.1, h: 0.02 });
  });

  it.each([[["box"]], [[]], [["small", "box"]]])("is that of the last one with %j selected", (selection) => {
    expect(sizeAfter(selection)).toEqual({ w: 0.4, h: 0.06 });
  });
});

describe("a click without a type when there is a checkbox", () => {
  const withBox = () => {
    const made = setup();
    made.editor.reset(form([field("box", "checkbox", { places: [place({ w: 0.05, h: 0.03 })] }), field("name")]));
    return made;
  };
  const boxes = ({ editor }: Setup) => editor.form.fields.filter((item) => item.type === "checkbox");

  it("makes a new one of the same size, three times in a row", () => {
    const made = withBox();
    for (const x of [0.3, 0.5, 0.7]) {
      made.placing.stroke(page, { x, y: 0.5 }, { x, y: 0.5 });
    }
    expect(boxes(made)).toHaveLength(4);
    expect(boxes(made).at(-1)!.places[0]).toMatchObject({ w: 0.05, h: 0.03, x: 0.675 });
    expect(made.editor.selection).toEqual([boxes(made).at(-1)!.id]);
  });

  it.each([[["name"]], [["name", "box"]]])("only deselects with %j selected", (selection) => {
    const made = withBox();
    made.editor.select(selection);
    made.placing.stroke(page, at, at);
    expect(made.editor.form.fields).toHaveLength(2);
    expect(made.editor.selection).toEqual([]);
  });

  it("makes nothing for a finger", () => {
    const made = withBox();
    made.placing.stroke(page, at, at, false, true);
    expect(made.editor.form.fields).toHaveLength(2);
  });
});
