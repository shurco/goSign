import { expect, it } from "vitest";
import { answerText } from "../display";
import { field } from "./form";

it("formats the answer of a number and of a date", () => {
  const price = field("price", "number", { look: { ...field("x").look, format: "eur" } });
  expect(answerText(price, 1234.5)).toBe("€1.234,50");
  expect(answerText(field("day", "date"), "2026-07-28")).toBe("28/07/2026");
});

it("keeps the comma of a number of the author, as the PDF does", () => {
  const price = field("price", "number", { read_only: true, look: { ...field("x").look, format: "eur" } });
  expect(answerText(price, "1,5")).toBe("1,5");
  expect(answerText(price, "1234.5")).toBe("€1.234,50");
});

it("reads a comma in the number of the signer", () => {
  const price = field("price", "number", { look: { ...field("x").look, format: "usd" } });
  expect(answerText(price, "1,5")).toBe("$1.50");
});
