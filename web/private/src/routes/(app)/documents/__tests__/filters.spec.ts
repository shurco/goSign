// jsdom has no layout, so the rule itself is checked.
import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const source = readFileSync(new URL("../+page.svelte", import.meta.url), "utf8");

it("shows every filter of the list on a phone, none behind the edge", () => {
  const phone = source.slice(source.indexOf("@media (max-width: 767.98px)"));

  expect(phone).toMatch(/\.filters :global\(\.tags\) \{[^}]*flex-wrap: wrap;/);
});
