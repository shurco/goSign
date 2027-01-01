import { describe, expect, it } from "vitest";
import type { Target } from "../batches";
import { suggestMapping } from "../match";

const contact = (role: string, part: "name" | "email" | "phone"): Target => ({
  key: `signer.${role}.${part}`,
  type: `signer_${part}`,
  role_id: role,
  role,
  name: "",
  required: part !== "phone"
});

const field = (id: string, name: string, role = "Employee"): Target => ({
  key: `field.${id}`,
  type: "text",
  role_id: role,
  role,
  name,
  required: false
});

describe("suggestMapping", () => {
  it("finds the contacts of the only signer by their usual names and the fields by theirs", () => {
    const targets = [
      contact("Сотрудник", "name"),
      contact("Сотрудник", "email"),
      contact("Сотрудник", "phone"),
      field("a", "Должность", "Сотрудник"),
      field("b", "Дата приёма", "Сотрудник")
    ];

    expect(suggestMapping(targets, ["ФИО", "E-mail", "должность", "дата приема", "Отдел"])).toEqual({
      "signer.Сотрудник.name": 0,
      "signer.Сотрудник.email": 1,
      "field.a": 2,
      "field.b": 3
    });
  });

  it("asks for the role in the name of the column when there are two signers", () => {
    const targets = [
      contact("Tenant", "name"),
      contact("Tenant", "email"),
      contact("Owner", "name"),
      contact("Owner", "email")
    ];

    expect(suggestMapping(targets, ["Email", "Tenant", "Tenant email", "Owner: name", "E-mail of the owner"])).toEqual({
      "signer.Tenant.name": 1,
      "signer.Tenant.email": 2,
      "signer.Owner.name": 3
    });
  });

  it("gives one column to a contact and to a field of the same name", () => {
    expect(suggestMapping([contact("Employee", "name"), field("a", "Name")], ["Name"])).toEqual({
      "signer.Employee.name": 0,
      "field.a": 0
    });
  });

  it("leaves a column without a name and a field without a name alone", () => {
    expect(suggestMapping([field("a", "")], ["", " "])).toEqual({});
  });
});
