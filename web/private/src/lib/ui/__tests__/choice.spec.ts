// jsdom has no layout, so the rule itself is checked.
import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const source = readFileSync(new URL("../Choice.svelte", import.meta.url), "utf8");

it("keeps the tags of a filter in one row that scrolls sideways on a phone", () => {
  const phone = source.slice(source.indexOf("@media (max-width: 767.98px)"));

  expect(phone).toMatch(/\.tags \{[^}]*flex-wrap: nowrap;[^}]*overflow-x: auto;/);
});
