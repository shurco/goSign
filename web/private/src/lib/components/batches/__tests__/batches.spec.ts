import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { firstDataLine, namedTargets, progressOf, rowProblems, stepOf, targetLabel, type Batch } from "../batches";

const counts = (over: Partial<Batch["counts"]> = {}) => ({
  ready: 0,
  invalid: 0,
  sent: 0,
  failed: 0,
  cancelled: 0,
  ...over
});

const batch = {
  columns: ["Full name", "Mail"],
  mapping: { "signer.r.name": 0, "signer.r.email": 1 },
  targets: [
    { key: "signer.r.name", type: "signer_name", role_id: "r", role: "Employee", name: "", required: true },
    { key: "signer.r.email", type: "signer_email", role_id: "r", role: "Employee", name: "", required: true }
  ]
} as unknown as Batch;

beforeEach(() => setLocale("en"));
afterEach(() => setLocale("en"));

describe("namedTargets", () => {
  it("names the signers of an imported form by their order, and keeps the other names", () => {
    const targets = [
      { key: "signer.a.name", role_id: "a", role: "" },
      { key: "signer.b.name", role_id: "b", role: "Owner" },
      { key: "signer.c.name", role_id: "c", role: "" },
      { key: "field.f", role_id: "c", role: "" }
    ];

    const named = namedTargets({ targets } as unknown as Batch).targets;

    expect(named.map((target) => target.role)).toEqual(["Signer 1", "Owner", "Signer 3", "Signer 3"]);
  });
});

describe("stepOf", () => {
  it.each([
    [null, null, 0],
    ["draft", null, 1],
    ["checked", null, 2],
    ["checked", "columns", 1],
    ["checked", "send", 3],
    ["running", null, 3],
    ["done", "columns", 3],
    ["cancelled", null, 3]
  ] as const)("is %s with the view %s at step %d", (state, view, step) => {
    expect(stepOf(state && ({ state } as Batch), view)).toBe(step);
  });

  it("goes back to the file for a list that was never sent and is erased", () => {
    const erased = (state: Batch["state"]) => ({ state, data_erased_at: "2027-02-01T10:00:00Z" });
    expect([stepOf(erased("draft"), null), stepOf(erased("checked"), "send"), stepOf(erased("done"), null)]).toEqual([
      0, 0, 3
    ]);
  });
});

describe("progressOf", () => {
  it("counts the rows that were to be sent, without the invalid ones", () => {
    const { sent, total } = progressOf(counts({ sent: 3, ready: 5, failed: 1, cancelled: 1, invalid: 7 }), "running");
    expect([sent, total]).toEqual([3, 10]);
  });

  it("draws what is sent as a line and what waits as dots", () => {
    const states = progressOf(counts({ sent: 96, ready: 118 }), "running").steps.map((step) => step.state);
    expect(states).toEqual([...Array(4).fill("open"), ...Array(6).fill("waiting")]);
  });

  it("draws loops when all has gone", () => {
    const states = progressOf(counts({ sent: 2 }), "done").steps.map((step) => step.state);
    expect(states).toEqual(Array(10).fill("done"));
  });

  it("cuts the line where the sending was stopped", () => {
    const states = progressOf(counts({ sent: 5, cancelled: 5 }), "cancelled").steps.map((step) => step.state);
    expect(states).toEqual([...Array(5).fill("open"), ...Array(5).fill("declined")]);
  });
});

describe("rowProblems", () => {
  it("translates a problem by its code and shows the cell it is about", () => {
    const row = {
      row: 3,
      state: "invalid" as const,
      data: ["Mira", "mira@example"],
      errors: [{ target: "signer.r.email", code: "invalid_email", message: "English" }]
    };

    expect(rowProblems(batch, row)).toEqual([
      { why: "This is not an email address.", value: "Employee: email: mira@example" }
    ]);
  });

  it("says that a cell is empty, and nothing of a cell for a problem of the whole row", () => {
    const row = {
      row: 5,
      state: "invalid" as const,
      data: ["", "a@example.com"],
      errors: [
        { target: "signer.r.name", code: "required", message: "English" },
        { code: "role_without_fields", message: "English" }
      ]
    };

    expect(rowProblems(batch, row)).toEqual([
      { why: "This is required.", value: "Employee: name: empty" },
      { why: "The template does not let this document be sent. Check it in the editor.", value: "" }
    ]);
  });
});

describe("targetLabel", () => {
  it("names the role only when there is more than one, or for a contact", () => {
    const field = { key: "field.a", type: "text", role_id: "r", role: "Employee", name: "Position", required: false };

    expect(targetLabel(field, false)).toBe("Position");
    expect(targetLabel(field, true)).toBe("Employee: Position");
    expect(targetLabel(batch.targets[0], false)).toBe("Employee: name");
  });
});

describe("firstDataLine", () => {
  it("reads the row under the header in the chosen encoding", async () => {
    // "Имя\r\nАнна;a@b.ru" in windows-1251
    const bytes = new Uint8Array([0xc8, 0xec, 0xff, 13, 10, 0xc0, 0xed, 0xed, 0xe0, 59, 97, 64, 98, 46, 114, 117]);

    expect(await firstDataLine(new File([bytes], "a.csv"), "windows-1251")).toBe("Анна;a@b.ru");
  });
});
