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

/** What the way back from the sign-in provider leaves for the sign-in page */
interface ProviderHandoff {
  /** The second step of a sign-in with 2FA */
  challenge?: string;
  /** Why the sign-in has not happened */
  problem?: string;
}

let returned: ProviderHandoff | null = null;

export function handBackFromProvider(handoff: ProviderHandoff): void {
  returned = handoff;
}

/** Gives the handoff once. */
export function takeFromProvider(): ProviderHandoff | null {
  const handoff = returned;
  returned = null;
  return handoff;
}
