import { beforeEach, describe, expect, it } from "vitest";
import { useConditions } from "@/composables/useConditions.svelte";
import type { Field, FieldCondition } from "@/models/template";
import { blankForm } from "./blank-form";

describe("useConditions - Operators of texts", () => {
  let fields = $state<Field[]>([]);
  let formData = $state<Record<string, any>>({});

  beforeEach(() => {
    ({ fields, formData } = blankForm());
  });

  describe("Equals Operator", () => {
    it("should return true when field value equals condition value", () => {
      formData.field_1 = "test";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "equals",
        value: "test"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return false when field value does not equal condition value", () => {
      formData.field_1 = "test";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "equals",
        value: "different"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });

    it("should handle numeric equality", () => {
      formData.field_2 = 42;

      const condition: FieldCondition = {
        field_id: "field_2",
        operator: "equals",
        value: 42
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });
  });

  describe("Not Equals Operator", () => {
    it("should return true when field value does not equal condition value", () => {
      formData.field_1 = "test";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "not_equals",
        value: "different"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return false when field value equals condition value", () => {
      formData.field_1 = "test";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "not_equals",
        value: "test"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });
  });

  describe("Contains Operator", () => {
    it("should return true when field value contains condition value", () => {
      formData.field_1 = "hello world";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "contains",
        value: "world"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return false when field value does not contain condition value", () => {
      formData.field_1 = "hello world";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "contains",
        value: "xyz"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });

    it("should handle case-sensitive matching", () => {
      formData.field_1 = "Hello World";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "contains",
        value: "hello"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });

    it("should convert non-string values to strings", () => {
      formData.field_2 = 12345;

      const condition: FieldCondition = {
        field_id: "field_2",
        operator: "contains",
        value: "234"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });
  });

  describe("Not Contains Operator", () => {
    it("should return true when field value does not contain condition value", () => {
      formData.field_1 = "hello world";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "not_contains",
        value: "xyz"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(true);
    });

    it("should return false when field value contains condition value", () => {
      formData.field_1 = "hello world";

      const condition: FieldCondition = {
        field_id: "field_1",
        operator: "not_contains",
        value: "world"
      };

      const { evaluateCondition } = useConditions(
        () => fields,
        () => formData
      );
      expect(evaluateCondition(condition)).toBe(false);
    });
  });
});
