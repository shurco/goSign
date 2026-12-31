import { expect, it } from "vitest";
import { mailbox, memberName, parseEmails } from "../people";
import type { OrganizationMember } from "@/models";

it.each([
  ["commas", "a@x.test,b@x.test, c@x.test", ["a@x.test", "b@x.test", "c@x.test"]],
  ["spaces and semicolons", "a@x.test b@x.test; c@x.test", ["a@x.test", "b@x.test", "c@x.test"]],
  ["new lines", "a@x.test\nb@x.test\r\nc@x.test\n", ["a@x.test", "b@x.test", "c@x.test"]],
  ["repeats, also in another case", "A@x.test, a@x.test,a@x.test b@x.test", ["A@x.test", "b@x.test"]],
  ["separators only", " ,, \n ; ", []],
  ["nothing", "", []],
  ["what is not an address stays for the server to refuse", "anna, b@x.test", ["anna", "b@x.test"]]
])("reads a list with %s", (_, text, emails) => {
  expect(parseEmails(text)).toEqual(emails);
});

it("names a member by the name, else by the address", () => {
  const member = { user_id: "u1", email: "anna@x.test", first_name: "Anna", last_name: "Berg" } as OrganizationMember;

  expect(memberName(member)).toBe("Anna Berg");
  expect(memberName({ ...member, first_name: "", last_name: "" })).toBe("anna@x.test");
  expect(mailbox("anna@x.test")).toBe("anna");
});
