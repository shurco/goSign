import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { contrast } from "@/ui/contrast";
import { ROLE_TONES, roleNumber, roleTone } from "./roles";
import { form } from "./testing";

const css = readFileSync(resolve(import.meta.dirname, "../ui/tokens.css"), "utf8");
const color = (name: string) => new RegExp(`--${name}: (#[0-9a-f]{6})`).exec(css)![1];

describe("colours of signers", () => {
  it.each(ROLE_TONES)("has a text of 4.5 to 1 on %s", (tone) => {
    expect(contrast(color(tone === "red" ? "paper" : "ink"), color(tone))).toBeGreaterThanOrEqual(4.5);
  });

  it("goes round after the fourth and numbers the signers from then on", () => {
    const roles = ["a", "b", "c", "d", "e"].map((id) => ({ id, name: id }));
    expect(roleTone(form([], { roles }), "e")).toBe("red");
    expect(roleNumber(form([], { roles }), "e")).toBe("5");
    expect(roleNumber(form(), "r1")).toBe("");
  });
});
