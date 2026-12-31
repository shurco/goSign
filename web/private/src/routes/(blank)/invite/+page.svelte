<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import type { InvitationDetails, Profile } from "@/models";
  import { ApiError, apiGet, apiPost, refusalText } from "@/services/api";
  import { acceptInvitation, logout } from "@/utils/auth";
  import { forgetInvitation, openInvitation, rememberInvitation } from "@/utils/invitation";
  import { takeFragment } from "@/utils/fragment";
  import { formatDate } from "@/utils/time";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import Button from "@/ui/Button.svelte";

  type View =
    | "loading"
    | "failed"
    | "incomplete"
    | "invalid"
    | "signedOut"
    | "accept"
    | "mismatch"
    | "alreadyMember"
    | "signInAgain";

  // The sign-in page comes back here without the token.
  const token = takeFragment().get("token") ?? openInvitation()?.token ?? "";

  let view = $state<View>("loading");
  let invitation = $state<InvitationDetails | null>(null);
  let userEmail = $state("");
  let isAccepting = $state(false);
  let acceptFailed = $state(false);
  /** Why the view is "failed". */
  let problem = $state("");

  const remember = () => rememberInvitation({ token, email: invitation!.email });

  function showInvalid(): void {
    forgetInvitation();
    view = "invalid";
  }

  async function load(): Promise<void> {
    if (!token) {
      view = "incomplete";
      return;
    }
    view = "loading";
    try {
      invitation = (await apiPost<InvitationDetails>("/invitations/preview", { token })).data;
    } catch (error) {
      if (error instanceof ApiError && error.code === "invitation_invalid") {
        showInvalid();
      } else {
        console.error("Failed to load the invitation:", error);
        problem = refusalText(error, t("invite.failed"));
        view = "failed";
      }
      return;
    }

    // Before the request below: if the session has ended, it goes to the sign-in page.
    remember();
    if (!localStorage.getItem("access_token")) {
      view = "signedOut";
      return;
    }
    try {
      userEmail = (await apiGet<Profile>("/users/me")).data.user.email;
    } catch (error) {
      console.error("Failed to load the user:", error);
      problem = refusalText(error, t("invite.failed"));
      view = localStorage.getItem("access_token") ? "failed" : "signedOut";
      return;
    }
    forgetInvitation();
    view = userEmail.toLowerCase() === invitation.email.toLowerCase() ? "accept" : "mismatch";
  }

  async function accept(): Promise<void> {
    isAccepting = true;
    acceptFailed = false;
    try {
      const result = await acceptInvitation(token);
      if (!result.joined) {
        if (result.code === "invitation_invalid") {
          showInvalid();
        } else if (result.code === "invitation_email_mismatch") {
          view = "mismatch";
        } else {
          acceptFailed = true;
        }
      } else if (!result.opened) {
        view = "signInAgain";
      } else if (result.alreadyMember) {
        view = "alreadyMember";
      } else {
        openApp();
      }
    } catch (error) {
      console.error("Failed to accept the invitation:", error);
      acceptFailed = true;
    } finally {
      isAccepting = false;
    }
  }

  /** Loads the app anew: this tab may have worked in another organization. */
  function openApp(): void {
    window.location.assign("/documents");
  }

  async function signOut(): Promise<void> {
    remember(); // the sign-in page comes back here
    await logout();
  }

  const invited = $derived(view === "signedOut" || view === "accept" || view === "mismatch" ? invitation : null);

  const tones = {
    loading: "lilac",
    failed: "red",
    incomplete: "red",
    invalid: "ink",
    signedOut: "lilac",
    accept: "lilac",
    mismatch: "red",
    alreadyMember: "mint",
    signInAgain: "mint"
  } as const;

  const lead = $derived(
    invited
      ? [
          invited.invited_by
            ? t("invite.invitedBy", { name: invited.invited_by, organization: invited.organization_name })
            : t("invite.invited", { organization: invited.organization_name }),
          t("invite.role", { role: t(`organizationMembers.${invited.role}`) }),
          t("invite.sentTo", { email: invited.email, date: formatDate(invited.expires_at) }),
          view === "signedOut" ? t("invite.signInFirst") : ""
        ]
          .filter(Boolean)
          .join(" ")
      : undefined
  );

  const status = $derived(
    view === "loading"
      ? t("invite.loading")
      : view === "alreadyMember" || view === "signInAgain"
        ? t(`invite.${view}`, { organization: invitation?.organization_name })
        : ""
  );

  const error = $derived(
    (
      {
        failed: problem,
        incomplete: t("auth.linkIncomplete"),
        invalid: t("invite.invalid"),
        mismatch: t("invite.mismatch", { email: userEmail }),
        accept: acceptFailed ? t("invite.acceptError") : ""
      } as Partial<Record<View, string>>
    )[view]
  );

  onMount(load);
</script>

<!-- Another link pasted into this tab changes only the fragment, and the page would not notice. -->
<svelte:window onhashchange={() => window.location.reload()} />

<AuthScreen
  tone={tones[view]}
  title={invited ? t("account.inviteTitle", { organization: invited.organization_name }) : t("invite.title")}
  large
  {lead}
  {status}
  {error}
  steps={invited
    ? [
        { label: invited.invited_by || invited.organization_name, state: "done" },
        { label: t("account.you"), state: "next" }
      ]
    : undefined}
>
  {#snippet footer()}
    {#if view === "failed"}
      <Button onclick={load}>{t("invite.tryAgain")}</Button>
    {:else if view === "invalid" || view === "incomplete" || view === "alreadyMember"}
      <Button onclick={openApp}>{t("invite.openApp")}</Button>
    {:else if view === "signInAgain"}
      <Button onclick={logout}>{t("auth.signin")}</Button>
    {:else if view === "signedOut"}
      <Button onclick={() => goto("/auth/signin")}>{t("auth.signin")}</Button>
      <Button kind="small" onclick={() => goto("/auth/signup")}>{t("auth.createAccount")}</Button>
    {:else if view === "mismatch"}
      <Button onclick={signOut}>{t("auth.signout")}</Button>
      <Button kind="small" onclick={openApp}>{t("invite.openApp")}</Button>
    {:else if view === "accept"}
      <Button busy={isAccepting} onclick={accept}>{t("invite.accept")}</Button>
    {/if}
  {/snippet}
</AuthScreen>
