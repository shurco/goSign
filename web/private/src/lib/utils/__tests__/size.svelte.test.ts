import { expect, it } from "vitest";
import { sizeText } from "../file";

it("writes a size in kilobytes, and a large one in megabytes", () => {
  expect([1, 2048, 1.5 * 1024 * 1024].map(sizeText)).toEqual(["1 kB", "2 kB", "1.5 MB"]);
});
