import { expect, it } from "vitest";
import { formatDays, parseDays } from "../reminders";

it.each([
  ["", []],
  ["  ", []],
  ["3, 7", [3, 7]],
  ["7 3;3,", [3, 7]],
  ["365", [365]]
])("reads %j", (text, days) => {
  expect(parseDays(text)).toEqual(days);
});

it.each(["0", "366", "-1", "1.5", "a", "1e2", "1 2 3 4 5 6 7 8 9 10 11"])("refuses %j", (text) => {
  expect(parseDays(text)).toBeNull();
});

it("writes the days with commas", () => {
  expect(formatDays([3, 7])).toBe("3, 7");
  expect(formatDays(null)).toBe("");
});
