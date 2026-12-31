import { afterEach, describe, expect, it, vi } from "vitest";
import { changeType } from "./commands/fields";
import { newField } from "./commands/factory";
import { field, form } from "./testing";

afterEach(() => vi.restoreAllMocks());

describe("the format of a new date", () => {
  it.each([
    ["en-US", "MM/DD/YYYY"],
    ["en-GB", "DD/MM/YYYY"],
    ["ru-RU", "DD/MM/YYYY"]
  ])("in %s is %s, also after a change of the type", (locale, format) => {
    vi.spyOn(navigator, "language", "get").mockReturnValue(locale);
    expect(newField("date", "r1").look.format).toBe(format);
    expect(changeType("a", "date")(form([field("a")])).fields[0].look.format).toBe(format);
  });
});
