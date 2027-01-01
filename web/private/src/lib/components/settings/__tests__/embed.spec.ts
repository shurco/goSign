import { describe, expect, it } from "vitest";
import { addressProblem } from "../embed.svelte";

describe("addressProblem", () => {
  it.each([
    ["*", "mask"],
    ["https://app.*.example.com", "mask"],
    ["*.example.com", "mask"],
    ["http://app.example.com", "https"],
    ["http://localhost.example.com", "https"],
    ["https://crm.example.com/sign", "path"],
    ["https://app.example.com?a=1", "path"],
    ["http://localhost:3000/sign", "path"],
    ["javascript:alert(1)", "address"],
    ["app.example.com", "address"],
    ["https://user@example.com", "address"]
  ])("of %s is %s", (address, problem) => {
    expect(addressProblem(address)).toBe(problem);
  });
});
