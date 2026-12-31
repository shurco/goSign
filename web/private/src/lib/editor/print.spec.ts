import { describe, expect, it } from "vitest";
import { SIGNING_DATE, type Field, type FieldType } from "./form";
import { formatDate, formatNumber, shownIn } from "./print";
import { field, place } from "./testing";

describe("a number", () => {
  it.each([
    ["", "1234.5"],
    ["comma", "1,234.5"],
    ["dot", "1.234,5"],
    ["space", "1 234,5"],
    ["usd", "$1,234.50"],
    ["eur", "€1.234,50"],
    ["gbp", "£1,234.50"],
    ["percent", "1234.5%"]
  ])("in the format %s is %s", (format, printed) => {
    expect(formatNumber("1234.5", format)).toBe(printed);
  });

  it("has the minus after the currency, and stays as typed when it is none", () => {
    expect(formatNumber("-1234.5", "usd")).toBe("$-1,234.50");
    expect(formatNumber("-1234.5", "comma")).toBe("-1,234.5");
    expect(formatNumber("-1234567", "comma")).toBe("-1,234,567");
    expect(formatNumber("about 5", "comma")).toBe("about 5");
    expect(formatNumber("12 pcs", "usd")).toBe("12 pcs");
    expect(formatNumber("0.0000001", "comma")).toBe("0.0000001");
  });

  it.each([
    ["0.125", "€0,12"],
    ["0.375", "€0,38"],
    ["2.625", "€2,62"],
    ["-0.125", "€-0,12"],
    ["1.005", "€1,00"]
  ])("rounds %s to %s as the server does", (value, printed) => {
    expect(formatNumber(value, "eur")).toBe(printed);
  });
});

describe("a date", () => {
  it.each([
    ["", "05/03/2026"],
    ["YYYY-MM-DD", "2026-03-05"],
    ["D.M.YY", "5.3.26"],
    ["MMMM D, YYYY", "March 5, 2026"],
    ["D MMM YYYY", "5 Mar 2026"],
    ["MMM D, YYYY", "Mar 5, 2026"]
  ])("in the format %s is %s", (format, printed) => {
    expect(formatDate("2026-03-05", format)).toBe(printed);
  });

  it("stays as it is when it is no date or the format has other letters", () => {
    expect(formatDate("soon", "")).toBe("soon");
    expect(formatDate("2026-02-30", "")).toBe("2026-02-30");
    expect(formatDate("2026-03-05", "DD hh")).toBe("2026-03-05");
    expect(formatDate("2026-03-05", "Monday")).toBe("2026-03-05");
    expect(formatDate("2026-13-01", "DD/MM/YYYY")).toBe("2026-13-01");
  });
});

const options = [
  { id: "y", label: "Yes" },
  { id: "n", label: "No" }
];

function shown(type: FieldType, patch: Partial<Field>, option_id?: string) {
  return shownIn(field("a", type, { options, ...patch }), place({ option_id }), "date of signing");
}

describe("what a place shows", () => {
  const mark = { kind: "mark" };
  const text = (value: string) => ({ kind: "text", text: value });

  it.each([
    ["a checked checkbox", shown("checkbox", { default: true }), mark],
    ["the place of the chosen option", shown("radio", { default: "Yes" }, "y"), mark],
    ["the place of another option", shown("radio", { default: "Yes" }, "n"), null],
    ["one place of a choice", shown("select", { default: "No" }), text("No")],
    ["one place of many choices", shown("multiple", { default: ["Yes", "No"] }), text("Yes, No")],
    ["a choice that there is not", shown("radio", { default: "Maybe" }), null],
    ["the date of signing", shown("date", { default: SIGNING_DATE }), text("date of signing")],
    ["cells", shown("cells", { default: "A B" }), { kind: "cells", text: "A B" }],
    ["a phone", shown("phone", { default: "+1 555" }), text("+1 555")],
    ["no value", shown("text", { default: "" }), null],
    ["a signature", shown("signature", {}), null]
  ])("%s", (_, got, expected) => {
    expect(got).toEqual(expected);
  });

  it("writes a number that is stored as one without an exponent", () => {
    expect(shown("number", { default: 1e-7 })).toEqual(text("0.0000001"));
  });
});
