/**
 * What the sign-up page gives to the sign-in page. It holds a password, so it lives in memory only:
 * after a reload the sign-in page shows its form.
 */
interface SignInHandoff {
  email: string;
  password: string;
  /** What has become of the invitation, if there is something to tell */
  note: string;
}

let pending: SignInHandoff | null = null;

export function handToSignIn(handoff: SignInHandoff): void {
  pending = handoff;
}

/** Gives the handoff once. */
export function takeSignIn(): SignInHandoff | null {
  const handoff = pending;
  pending = null;
  return handoff;
}
