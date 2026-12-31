// jsdom has no layout, so the rules themselves are checked.
import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const read = (name: string) => readFileSync(new URL(`../${name}.svelte`, import.meta.url), "utf8");
const after = (source: string, query: string) => source.slice(source.indexOf(query));

it("makes room for the pad on a low screen", () => {
  expect(after(read("Question"), "@media (max-height: 700px)")).toContain("--strip: 88px");
  expect(after(read("Screen"), "@media (max-height: 700px)")).toMatch(/main \{[^}]*gap: 10px;/);
  expect(read("DocumentView")).toContain("height: var(--strip, 160px)");
});
