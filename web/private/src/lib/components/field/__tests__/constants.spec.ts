import { describe, expect, it } from "vitest";
import { fieldIcons, fieldNames, paletteTypes } from "../constants";

describe("paletteTypes", () => {
  it("does not offer payment for new fields", () => {
    expect(paletteTypes).not.toContain("payment");
  });

  it("offers every other field type", () => {
    expect(paletteTypes).toContain("signature");
    expect(paletteTypes).toHaveLength(Object.keys(fieldIcons).length - 1);
  });

  it("keeps the name and icon of payment fields in old templates", () => {
    expect(fieldNames.payment).toBe("Payment");
    expect(fieldIcons.payment).toBe("credit-card");
  });
});
