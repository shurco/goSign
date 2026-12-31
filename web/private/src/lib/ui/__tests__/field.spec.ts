// jsdom has no layout, so the rule itself is checked.
import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const source = readFileSync(new URL("../Field.svelte", import.meta.url), "utf8");

it("rings a wrong field in the colour of the text of its band", () => {
  expect(source).toMatch(/\.wrong:not\(\.large\) :is\(input, textarea, select\) \{\s*box-shadow: [^;]*var\(--error\);/);
});
