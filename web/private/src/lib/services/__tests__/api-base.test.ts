import { expect, it } from "vitest";
import { requiresAuth } from "../api-base";

it.each([
  ["/v1/invitations/accept", true],
  ["/v1/invitations/preview", false],
  ["/v1/members/invitations", true],
  ["/v1/auth/signin", false],
  ["/v1/auth/2fa/challenge", false],
  ["/v1/auth/2fa/setup", true],
  ["/v1/auth/2fa/recovery-codes", true],
  ["/v1/sign/abc", false],
  ["/other/invitations/accept", false]
])("requiresAuth(%s) is %s", (path, want) => {
  expect(requiresAuth(path)).toBe(want);
});
