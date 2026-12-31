import { describe, expect, it } from "vitest";
import { fieldIcons, fieldNames } from "../constants";

describe("field constants", () => {
  it("keeps the name and icon of payment fields in old templates", () => {
    expect(fieldNames.payment).toBe("Payment");
    expect(fieldIcons.payment).toBe("credit-card");
  });
});
