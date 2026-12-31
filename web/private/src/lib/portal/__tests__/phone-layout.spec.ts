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

it("does not move the pad of a phone when its link comes or goes", () => {
  const phone = after(read("SignaturePad"), "@media (max-width: 479.98px)");

  expect(phone).toMatch(/\.top > :global\(\.button\) \{[^}]*position: absolute;/);
});

it("keeps the answer and Change of a review row on the right", () => {
  expect(read("Review")).toMatch(/\.row > :first-child \{\s*margin-right: auto;/);
});
