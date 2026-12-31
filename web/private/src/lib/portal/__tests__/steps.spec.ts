import { describe, expect, it } from "vitest";
import { resolveStep, stepsFor } from "../steps";
import { field, form } from "./form";

const me = { state: "opened" as const, role_id: "r1", name: "Mira", email: "mira@example.test" };
const when = [{ field_id: "vat", op: "equals" as const, value: true }];
const document = form(
  field("vat", "checkbox", { required: false }),
  field("number", "text", { rules: [{ action: "show", match: "all", when }] }),
  field("city"),
  field("today", "date", { default: "{{date}}" }),
  field("note", "text", { read_only: true })
);
const keys = (answers: Record<string, unknown>) => stepsFor(document, answers, me).map((step) => step.key);

describe("stepsFor", () => {
  it("asks the name only when it or the address is missing", () => {
    expect(keys({})[0]).toBe("intro");
    expect(stepsFor(document, {}, { ...me, email: "" })[0].kind).toBe("identify");
  });

  it("adds and removes a step with a condition and keeps the number of the current one", () => {
    expect(keys({ vat: false })).toEqual(["intro", "vat", "city", "review"]);
    expect(keys({ vat: true })).toEqual(["intro", "vat", "number", "city", "review"]);
    const current = resolveStep(stepsFor(document, { vat: true }, me), document, "city");
    expect(current.key).toBe("city");
  });

  it("gives the place of a hidden question to the next one", () => {
    const steps = stepsFor(document, { vat: false }, me);
    expect(resolveStep(steps, document, "number").key).toBe("city");
    expect(resolveStep(steps, document, "nothing").key).toBe("intro");
  });
});
