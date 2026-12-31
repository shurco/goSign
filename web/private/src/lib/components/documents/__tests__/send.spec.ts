import { describe, expect, it } from "vitest";
import { field, form } from "@/editor/testing";
import { checkSend, dayIn, draftBody, endOfDay, peopleOf, sendWarnings, type Person } from "../send";

const person = (role_id: string, more: Partial<Person> = {}): Person => ({
  role_id,
  name: "",
  email: "",
  phone: "",
  ...more
});

const people = (count: number, more: (n: number) => Partial<Person> = () => ({})) =>
  Array.from({ length: count }, (_, i) => person(`r${i + 1}`, more(i + 1)));

const input = (list: Person[], more: Partial<Parameters<typeof checkSend>[0]> = {}) => ({
  chosen: true,
  people: list,
  date: "",
  today: "2027-01-10",
  ...more
});

describe.each([1, 2, 10])("%i people", (count) => {
  const fields = (list: Person[], way: "send" | "links") => checkSend(input(list), way).map((p) => p.field);
  const every = (list: Person[]) => list.map((_, i) => `signer-${i}-email`);

  it("needs an address or a phone for each one to send, nothing to get links", () => {
    const empty = people(count);
    expect(fields(empty, "send")).toEqual(every(empty));
    expect(fields(empty, "links")).toEqual([]);
  });

  it("takes an address, and a phone instead of it", () => {
    expect(
      fields(
        people(count, (n) => ({ email: `p${n}@x.test` })),
        "send"
      )
    ).toEqual([]);
    expect(
      fields(
        people(count, () => ({ phone: "+15551234567" })),
        "send"
      )
    ).toEqual([]);
  });

  it("refuses a wrong address both ways", () => {
    const wrong = people(count, () => ({ email: "anna@example" }));
    expect(fields(wrong, "send")).toEqual(every(wrong));
    expect(fields(wrong, "links")).toEqual(every(wrong));
  });
});

it("needs a document, and a date that has not passed", () => {
  const one = people(1, () => ({ email: "a@x.test" }));
  expect(checkSend(input(one, { chosen: false }), "send").map((p) => p.field)).toEqual(["document"]);
  expect(checkSend(input(one, { date: "2027-01-09" }), "send").map((p) => p.field)).toEqual(["date"]);
  expect(checkSend(input(one, { date: "2027-01-10" }), "send")).toEqual([]);
});

describe("what does not stop the sending", () => {
  const signature = (methods: ("drawn" | "typed")[]) =>
    form([field("s", "signature", { look: { ...field("s").look, methods } })]);

  it("warns about one address for two people", () => {
    const list = people(2, () => ({ email: "A@x.test" }));
    expect(sendWarnings(list, signature([]))).toHaveLength(1);
  });

  it("warns that a signer with only a phone gets no email", () => {
    expect(sendWarnings([person("a", { phone: "+15551234567" })], signature([]))).toHaveLength(1);
  });

  it("warns about a document with nothing to sign", () => {
    expect(sendWarnings(people(1), form([field("t")]))).toHaveLength(1);
  });

  it("warns when a signature can only be drawn", () => {
    expect(sendWarnings(people(1), signature(["drawn"]))).toHaveLength(1);
    expect(sendWarnings(people(1), signature(["drawn", "typed"]))).toEqual([]);
  });
});

describe("the people of the roles", () => {
  const roles = (...ids: string[]) => ids.map((id) => ({ id, name: id.toUpperCase() }));

  it("keeps the order and the names, and drops and adds roles", () => {
    const before = [person("b", { name: "Bob" }), person("a", { name: "Ann" })];
    expect(peopleOf(roles("a", "b", "c"), before).map((p) => [p.role_id, p.name])).toEqual([
      ["b", "Bob"],
      ["a", "Ann"],
      ["c", ""]
    ]);
    expect(peopleOf(roles("a"), before).map((p) => p.name)).toEqual(["Ann"]);
  });

  it("gives the names by place to the roles of another document", () => {
    const before = [person("a", { name: "Ann" }), person("b", { name: "Bob" })];
    expect(peopleOf(roles("x", "y"), before).map((p) => [p.role_id, p.name])).toEqual([
      ["x", "Ann"],
      ["y", "Bob"]
    ]);
  });
});

describe("the body of a document", () => {
  const list = [person("a", { email: " a@x.test " }), person("b", { phone: "1" }), person("c", { email: "half@" })];

  it("sends an email to those with an address, in their order", () => {
    expect(draftBody(list, "sequential", "send")).toMatchObject([
      { role_id: "a", email: "a@x.test", delivery: "email", position: 1 },
      { role_id: "b", delivery: "link", position: 2 },
      { role_id: "c", email: "", delivery: "link", position: 3 }
    ]);
  });

  it("gives everybody a link, all at once", () => {
    expect(draftBody(list, "parallel", "links").map((s) => [s.delivery, s.position])).toEqual([
      ["link", 1],
      ["link", 1],
      ["link", 1]
    ]);
  });
});

it("ends the deadline with the day in the zone of the organization", () => {
  expect(endOfDay("2027-01-15", "UTC")).toBe("2027-01-15T23:59:59.000Z");
  expect(endOfDay("2027-01-15", "Asia/Tokyo")).toBe("2027-01-15T14:59:59.000Z");
  expect(endOfDay("2027-07-15", "Europe/Berlin")).toBe("2027-07-15T21:59:59.000Z");
  expect(dayIn(new Date("2027-01-15T23:30:00Z"), "Asia/Tokyo")).toBe("2027-01-16");
});
