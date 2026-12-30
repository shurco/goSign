import { beforeEach, describe, expect, it } from "vitest";
import { useConditions } from "@/composables/useConditions.svelte";
import type { Field } from "@/models/template";
import { blankForm } from "./blank-form";

describe("useConditions - Actions", () => {
  let fields = $state<Field[]>([]);
  let formData = $state<Record<string, any>>({});

  beforeEach(() => {
    ({ fields, formData } = blankForm());
  });

  describe("Field State Calculation - Show Action", () => {
    it("should show field when condition is met with show action", () => {
      formData.field_1 = "test";

      fields[2].condition_groups = [
        {
          logic: "AND",
          conditions: [
            {
              field_id: "field_1",
              operator: "equals",
              value: "test"
            }
          ],
          action: "show"
        }
      ];

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[2]);
      expect(state.visible).toBe(true);
    });

    it("should hide field when condition is not met with show action", () => {
      formData.field_1 = "different";

      fields[2].condition_groups = [
        {
          logic: "AND",
          conditions: [
            {
              field_id: "field_1",
              operator: "equals",
              value: "test"
            }
          ],
          action: "show"
        }
      ];

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[2]);
      expect(state.visible).toBe(false);
    });
  });

  describe("Field State Calculation - Hide Action", () => {
    it("should hide field when condition is met with hide action", () => {
      formData.field_1 = "test";

      fields[2].condition_groups = [
        {
          logic: "AND",
          conditions: [
            {
              field_id: "field_1",
              operator: "equals",
              value: "test"
            }
          ],
          action: "hide"
        }
      ];

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[2]);
      expect(state.visible).toBe(false);
    });
  });

  describe("Field State Calculation - Require Action", () => {
    it("should make field required when condition is met with require action", () => {
      formData.field_1 = "test";

      fields[2].condition_groups = [
        {
          logic: "AND",
          conditions: [
            {
              field_id: "field_1",
              operator: "equals",
              value: "test"
            }
          ],
          action: "require"
        }
      ];

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[2]);
      expect(state.required).toBe(true);
    });

    it("should not make field required when condition is not met", () => {
      formData.field_1 = "different";

      fields[2].required = false;
      fields[2].condition_groups = [
        {
          logic: "AND",
          conditions: [
            {
              field_id: "field_1",
              operator: "equals",
              value: "test"
            }
          ],
          action: "require"
        }
      ];

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[2]);
      expect(state.required).toBe(false);
    });
  });

  describe("Field State Calculation - Disable Action", () => {
    it("should disable field when condition is met with disable action", () => {
      formData.field_1 = "test";

      fields[2].condition_groups = [
        {
          logic: "AND",
          conditions: [
            {
              field_id: "field_1",
              operator: "equals",
              value: "test"
            }
          ],
          action: "disable"
        }
      ];

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[2]);
      expect(state.disabled).toBe(true);
    });
  });

  describe("Multiple Condition Groups", () => {
    it("should apply multiple condition groups correctly", () => {
      formData.field_1 = "test";
      formData.field_2 = 10;

      fields[2].condition_groups = [
        {
          logic: "AND",
          conditions: [
            {
              field_id: "field_1",
              operator: "equals",
              value: "test"
            }
          ],
          action: "show"
        },
        {
          logic: "AND",
          conditions: [
            {
              field_id: "field_2",
              operator: "greater_than",
              value: 5
            }
          ],
          action: "require"
        }
      ];

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[2]);
      expect(state.visible).toBe(true);
      expect(state.required).toBe(true);
    });
  });
});
