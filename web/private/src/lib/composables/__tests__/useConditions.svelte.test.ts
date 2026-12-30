import { beforeEach, describe, expect, it } from "vitest";
import { useConditions } from "@/composables/useConditions.svelte";
import type { ConditionAction, ConditionOperator, Field, FieldCondition, FieldConditionGroup } from "@/models/template";
import { blankForm } from "./blank-form";
import conditionCases from "../../../../../../fixtures/conditions.json";

interface SharedRule {
  action: ConditionAction;
  match: "all" | "any";
  when: { field_id: string; op: ConditionOperator; value: unknown }[];
}

interface SharedCase {
  name: string;
  required: boolean;
  rules: SharedRule[];
  fields?: { id: string; rules: SharedRule[] }[];
  values: Record<string, unknown>;
  state: { visible: boolean; required: boolean; disabled: boolean };
}

function sharedField(id: string, rules: SharedRule[], required = false): Field {
  return {
    id,
    type: "text",
    name: id,
    submitter_id: "",
    required,
    condition_groups: rules.map(({ action, match, when }) => ({
      action,
      logic: match === "all" ? "AND" : "OR",
      conditions: when.map(({ field_id, op, value }) => ({ field_id, operator: op, value }))
    }))
  };
}

// The server runs the same file in internal/docform/rules_test.go.
describe("useConditions - cases shared with the server", () => {
  it.each(conditionCases as SharedCase[])("$name", ({ required, rules, fields = [], values, state }) => {
    const all = [sharedField("target", rules, required), ...fields.map((f) => sharedField(f.id, f.rules))];

    const conditions = useConditions(
      () => all,
      () => values
    );
    expect(conditions.fieldStates.target).toEqual(state);
  });
});

describe("useConditions - Groups and states", () => {
  let fields = $state<Field[]>([]);
  let formData = $state<Record<string, any>>({});

  beforeEach(() => {
    ({ fields, formData } = blankForm());
  });

  describe("AND Logic in Condition Groups", () => {
    it("should return true when all conditions in AND group are met", () => {
      formData.field_1 = "test";
      formData.field_2 = 10;

      const group: FieldConditionGroup = {
        logic: "AND",
        conditions: [
          {
            field_id: "field_1",
            operator: "equals",
            value: "test"
          },
          {
            field_id: "field_2",
            operator: "greater_than",
            value: 5
          }
        ],
        action: "show"
      };

      const { evaluateGroup } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateGroup(group)).toBe(true);
    });

    it("should return false when any condition in AND group is not met", () => {
      formData.field_1 = "test";
      formData.field_2 = 3;

      const group: FieldConditionGroup = {
        logic: "AND",
        conditions: [
          {
            field_id: "field_1",
            operator: "equals",
            value: "test"
          },
          {
            field_id: "field_2",
            operator: "greater_than",
            value: 5
          }
        ],
        action: "show"
      };

      const { evaluateGroup } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateGroup(group)).toBe(false);
    });
  });

  describe("OR Logic in Condition Groups", () => {
    it("should return true when any condition in OR group is met", () => {
      formData.field_1 = "test";
      formData.field_2 = 3;

      const group: FieldConditionGroup = {
        logic: "OR",
        conditions: [
          {
            field_id: "field_1",
            operator: "equals",
            value: "test"
          },
          {
            field_id: "field_2",
            operator: "greater_than",
            value: 5
          }
        ],
        action: "show"
      };

      const { evaluateGroup } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateGroup(group)).toBe(true);
    });

    it("should return false when no conditions in OR group are met", () => {
      formData.field_1 = "different";
      formData.field_2 = 3;

      const group: FieldConditionGroup = {
        logic: "OR",
        conditions: [
          {
            field_id: "field_1",
            operator: "equals",
            value: "test"
          },
          {
            field_id: "field_2",
            operator: "greater_than",
            value: 5
          }
        ],
        action: "show"
      };

      const { evaluateGroup } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateGroup(group)).toBe(false);
    });
  });

  describe("Field States Computed", () => {
    it("should compute states for all fields", () => {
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

      const conditions = useConditions(
        () => fields,
        () => formData
      );
      expect(conditions.fieldStates).toHaveProperty("field_1");
      expect(conditions.fieldStates).toHaveProperty("field_2");
      expect(conditions.fieldStates).toHaveProperty("field_3");
      expect(conditions.fieldStates.field_3.visible).toBe(true);
    });

    it("should update states reactively when formData changes", () => {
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

      const conditions = useConditions(
        () => fields,
        () => formData
      );
      expect(conditions.fieldStates.field_3.visible).toBe(true);

      formData.field_1 = "different";
      expect(conditions.fieldStates.field_3.visible).toBe(false);
    });
  });

  describe("Edge Cases", () => {
    it("should handle field with no condition groups", () => {
      fields[0].condition_groups = undefined;

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[0]);
      expect(state.visible).toBe(true);
      expect(state.required).toBe(false);
      expect(state.disabled).toBe(false);
    });

    it("should handle field with empty condition groups array", () => {
      fields[0].condition_groups = [];

      const { getFieldState } = useConditions(
        () => fields,
        () => formData
      );
      const state = getFieldState(fields[0]);
      expect(state.visible).toBe(true);
      expect(state.required).toBe(false);
      expect(state.disabled).toBe(false);
    });

    it("should handle missing field in formData", () => {
      delete formData.field_1;

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "is_empty",
        value: null
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should handle unknown operator gracefully", () => {
      formData.field_1 = "test";

      const condition = {
        field_id: "field_1",
        operator: "unknown_operator" as ConditionOperator,
        value: "test"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });
  });
});
