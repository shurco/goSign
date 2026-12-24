import { flushSync, mount, unmount } from "svelte";
import { describe, expect, it } from "vitest";
import FieldFormDrawer from "../FieldFormDrawer.svelte";

describe("FieldFormDrawer", () => {
  it("lets the signer fill a required field stored with a legacy formula", () => {
    // Shape of a field saved before the formula engine was removed.
    const field = JSON.parse(`{
      "id": "total", "submitter_id": "s1", "name": "Total", "type": "number", "required": true,
      "formula": "a + b", "preferences": { "formula": "a + b" }
    }`);

    const drawer = mount(FieldFormDrawer, {
      target: document.body,
      props: {
        isOpen: true,
        field,
        allFields: [field],
        filledFieldIds: [],
        fieldStates: {},
        fieldErrors: {},
        signatureIds: {},
        getFieldLabel: () => "Total",
        getCellCount: () => 0,
        getSignatureFormat: () => "",
        hasWithSignatureId: () => false,
        isFieldFilled: () => false,
        canGoPrev: false,
        canGoNext: false,
        isFormValid: false,
        isSubmitting: false,
        prevUnfilledIndex: -1,
        nextUnfilledIndex: -1
      }
    });
    flushSync();

    const input = document.querySelector("input");
    expect(input?.readOnly).toBe(false);
    expect(input?.type).toBe("number");

    unmount(drawer);
  });
});
