import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { contrast, inkOn } from "../contrast";

const css = readFileSync(resolve(import.meta.dirname, "../tokens.css"), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");

/** Variables of a surface: the rules of :root and then those that name the tone, as the cascade does. */
function variables(tone: string): Map<string, string> {
  const found = new Map<string, string>();
  for (const [, selectors, body] of css.matchAll(/([^{}]+)\{([^}]*)\}/g)) {
    const applies = selectors
      .split(",")
      .map((selector) => selector.trim())
      .some(
        (selector) =>
          selector === ":root" ||
          selector === `[data-tone="${tone}"]` ||
          (selector === '[data-tone]:not([data-tone="plain"])' && tone !== "plain")
      );
    if (applies) {
      for (const [, name, value] of body.matchAll(/(--[\w-]+):\s*([^;]+);/g)) {
        found.set(name, value.trim());
      }
    }
  }
  return found;
}

function color(tone: string, name: string): string {
  const value = variables(tone).get(name) ?? "";
  const reference = value.match(/^var\((--[\w-]+)\)$/)?.[1];
  const result = reference ? color(tone, reference) : value;
  expect(result, `${name} on ${tone}`).toMatch(/^#[0-9a-f]{6}$/);
  return result;
}

describe("contrast", () => {
  it("counts by WCAG and does not depend on the order", () => {
    expect(contrast("#000", "#ffffff")).toBeCloseTo(21);
    expect(contrast("#ffffff", "#000")).toBeCloseTo(21);
    expect(contrast("#fff", "#fff")).toBe(1);
    expect(contrast("#767676", "#fff")).toBeCloseTo(4.54, 2);
  });

  it("chooses the readable text for a colour of a brand", () => {
    expect(inkOn("#d42c0c")).toBe("#fff");
    expect(inkOn("#160a06")).toBe("#fff");
    expect(inkOn("#ffc93d")).toBe("#000");
    expect(inkOn("#fff")).toBe("#000");
  });

  // A sample of brand colours, with the greys around #777, where ink and white both stay below 4.5.
  it.each([
    "#000000",
    "#ffffff",
    "#4f46e5",
    "#5b3df5",
    "#d42c0c",
    "#ffc93d",
    "#c7b5ff",
    "#a9ecc3",
    "#1d4ed8",
    "#0e7490",
    "#15803d",
    "#a16207",
    "#ea580c",
    "#dc2626",
    "#db2777",
    "#7c3aed",
    "#64748b",
    "#22c55e",
    "#38bdf8",
    "#f5f5f4",
    "#777777",
    "#7a7a7a"
  ])("keeps the text on %s readable", (color) => {
    expect(contrast(inkOn(color), color)).toBeGreaterThanOrEqual(4.5);
  });
});

describe("tokens", () => {
  const texts = [
    ["--text", "--band"],
    ["--text-2", "--band"],
    ["--error", "--band"],
    ["--on-band", "--band"],
    ["--on-band-flip", "--on-band"]
  ];

  it.each(["plain", "red", "yellow", "lilac", "mint", "ink"])("keep text readable on %s", (tone) => {
    for (const [text, surface] of texts) {
      expect(contrast(color(tone, text), color(tone, surface)), `${text} on ${surface}`).toBeGreaterThanOrEqual(4.5);
    }
  });

  it("keep text readable on a row under the pointer", () => {
    expect(contrast(color("plain", "--text"), color("plain", "--hover"))).toBeGreaterThanOrEqual(4.5);
    expect(contrast(color("plain", "--text-2"), color("plain", "--hover"))).toBeGreaterThanOrEqual(4.5);
  });

  it("keep the border of a field visible", () => {
    expect(contrast(color("plain", "--field-border"), color("plain", "--paper"))).toBeGreaterThanOrEqual(3);
  });
});
