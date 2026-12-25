import { expect, it } from "vitest";
import { requiresAuth } from "../api-base";

it.each([
  ["/v1/invitations/abc/accept", true],
  ["/v1/invitations/abc", false],
  ["/v1/invitations/accept", false],
  ["/v1/members/invitations", true],
  ["/v1/auth/signin", false],
  ["/v1/public/sign/abc", false],
  ["/other/invitations/abc/accept", false]
])("requiresAuth(%s) is %s", (path, want) => {
  expect(requiresAuth(path)).toBe(want);
});
