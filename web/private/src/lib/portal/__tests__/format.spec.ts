import { expect, it } from "vitest";
import { answerText } from "../display";
import { formatDate, formatNumber } from "../format";
import { field } from "./form";

it.each([
  ["", "1234.5", "1234.5"],
  ["comma", "1234.5", "1,234.5"],
  ["dot", "1234.5", "1.234,5"],
  ["space", "1234.5", "1 234,5"],
  ["usd", "1234.5", "$1,234.50"],
  ["eur", "1234.5", "€1.234,50"],
  ["gbp", "1234.5", "£1,234.50"],
  ["percent", "1234.5", "1234.5%"],
  ["usd", "1,5", "$1.50"],
  ["usd", "-1234.5", "$-1,234.50"],
  ["usd", "0.125", "$0.12"],
  ["usd", "0.375", "$0.38"],
  ["comma", "-1234567", "-1,234,567"],
  ["comma", "about 5", "about 5"]
])("writes a number with the format %j: %s", (format, value, written) => {
  expect(formatNumber(value, format)).toBe(written);
});

it.each([
  ["", "28/07/2026"],
  ["YYYY-MM-DD", "2026-07-28"],
  ["D.M.YY", "28.7.26"],
  ["MMM D, YYYY", "Jul 28, 2026"],
  ["MMMM D, YYYY", "July 28, 2026"],
  ["DD/MM/YYYY hh", "2026-07-28"],
  ["Monday", "2026-07-28"]
])("writes a date with the pattern %j", (pattern, written) => {
  expect(formatDate("2026-07-28", pattern)).toBe(written);
});

it("keeps what is no date", () => {
  expect(formatDate("2026-13-01", "DD/MM/YYYY")).toBe("2026-13-01");
  expect(formatDate("2026-02-30", "")).toBe("2026-02-30");
});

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
