import { beforeEach, describe, expect, it } from "vitest";
import { useConditions } from "@/composables/useConditions.svelte";
import type { Field, FieldCondition } from "@/models/template";
import { blankForm } from "./blank-form";

describe("useConditions - Operators of numbers and empty values", () => {
  let fields = $state<Field[]>([]);
  let formData = $state<Record<string, any>>({});

  beforeEach(() => {
    ({ fields, formData } = blankForm());
  });

  describe("Greater Than Operator", () => {
    it("should return true when field value is greater than condition value", () => {
      formData.field_2 = 10;

      const condition: FieldCondition = {
        field_id: "field_2",
        operator: "greater_than",
        value: 5
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return false when field value is not greater than condition value", () => {
      formData.field_2 = 5;

      const condition: FieldCondition = {
        field_id: "field_2",
        operator: "greater_than",
        value: 10
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });

    it("should handle string numbers", () => {
      formData.field_1 = "10";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "greater_than",
        value: "5"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return false when values are equal", () => {
      formData.field_2 = 5;

      const condition: FieldCondition = {
        field_id: "field_2",
        operator: "greater_than",
        value: 5
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });
  });

  describe("Less Than Operator", () => {
    it("should return true when field value is less than condition value", () => {
      formData.field_2 = 5;

      const condition: FieldCondition = {
        field_id: "field_2",
        operator: "less_than",
        value: 10
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return false when field value is not less than condition value", () => {
      formData.field_2 = 10;

      const condition: FieldCondition = {
        field_id: "field_2",
        operator: "less_than",
        value: 5
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });

    it("should return false when values are equal", () => {
      formData.field_2 = 5;

      const condition: FieldCondition = {
        field_id: "field_2",
        operator: "less_than",
        value: 5
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });
  });

  describe("Is Empty Operator", () => {
    it("should return true when field value is empty string", () => {
      formData.field_1 = "";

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

    it("should return true when field value is null", () => {
      formData.field_1 = null;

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

    it("should return true when field value is undefined", () => {
      formData.field_1 = undefined;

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

    it("should return true when field value is empty array", () => {
      formData.field_1 = [];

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

    it("should return false when field value is not empty", () => {
      formData.field_1 = "test";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "is_empty",
        value: null
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });

    it("should return false when field value is non-empty array", () => {
      formData.field_1 = ["item1", "item2"];

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "is_empty",
        value: null
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });
  });

  describe("Is Not Empty Operator", () => {
    it("should return true when field value is not empty", () => {
      formData.field_1 = "test";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "is_not_empty",
        value: null
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return true when field value is non-empty array", () => {
      formData.field_1 = ["item1"];

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "is_not_empty",
        value: null
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return false when field value is empty string", () => {
      formData.field_1 = "";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "is_not_empty",
        value: null
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });

    it("should return false when field value is empty array", () => {
      formData.field_1 = [];

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "is_not_empty",
        value: null
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });
  });
});
