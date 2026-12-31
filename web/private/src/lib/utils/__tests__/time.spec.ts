import { describe, expect, it } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { formatDay, formatMoment } from "../time";

// Local times, so that the days do not depend on the zone of the machine
const at = (day: number, hour: number) => new Date(2026, 11, day, hour, 20).toISOString();
const now = new Date(2026, 11, 20, 0, 30);

describe("formatDay", () => {
  it.each([
    [19, 23, "yesterday"],
    [20, 23, "today"],
    [21, 1, "tomorrow"],
    [23, 12, "Dec 23"]
  ])("names day %i, hour %i: %s", (day, hour, want) => {
    setLocale("en");

    expect(formatDay(at(day, hour), now)).toBe(want);
  });
});

it("adds the time and the zone", () => {
  setLocale("en");

  expect(formatMoment(at(19, 18), now)).toMatch(/^yesterday, 6:20\sPM \S+/);
});
