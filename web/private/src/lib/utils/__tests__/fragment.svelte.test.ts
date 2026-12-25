import { afterEach, expect, it } from "vitest";
import { takeFragment } from "../fragment";

afterEach(() => history.replaceState(null, "", "/"));

it("takes the values out of the address and the history", () => {
  history.pushState({ router: 1 }, "", "/auth/verify-email?lang=en#token=a%2Bb&other=c");
  const entries = history.length;

  const values = takeFragment();

  expect([values.get("token"), values.get("other")]).toEqual(["a+b", "c"]);
  expect(location.pathname + location.search + location.hash).toBe("/auth/verify-email?lang=en");
  expect(history.length).toBe(entries);
  expect(history.state).toEqual({ router: 1 });
  expect(takeFragment().get("token")).toBeNull();
});
