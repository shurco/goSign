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
  import Button from "@/components/ui/Button.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";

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
    window.location.assign("/dashboard");
  }

  async function signOut(): Promise<void> {
    remember(); // the sign-in page comes back here
    await logout();
  }

  onMount(load);
</script>

<!-- Another link pasted into this tab changes only the fragment, and the page would not notice. -->
<svelte:window onhashchange={() => window.location.reload()} />

<div class="auth-page">
  <div class="auth-card">
    <div class="auth-header">
      <span class="auth-mark">
        <SvgIcon name="logo" width="26" height="26" />
      </span>
      <h1 class="auth-title">{t("invite.title")}</h1>
    </div>

    {#if view === "loading"}
      <p class="auth-subtitle" role="status">{t("invite.loading")}</p>
    {:else if view === "failed"}
      <div class="auth-error" role="alert">{problem}</div>
      <Button size="lg" class="w-full" onclick={load}>{t("invite.tryAgain")}</Button>
    {:else if view === "invalid" || view === "incomplete"}
      <div class="auth-error" role="alert">
        {t(view === "invalid" ? "invite.invalid" : "auth.linkIncomplete")}
      </div>
      <Button size="lg" class="w-full" onclick={openApp}>{t("invite.openApp")}</Button>
    {:else if view === "alreadyMember"}
      <div class="auth-success" role="status">
        {t("invite.alreadyMember", { organization: invitation?.organization_name })}
      </div>
      <Button size="lg" class="w-full" onclick={openApp}>{t("invite.openApp")}</Button>
    {:else if view === "signInAgain"}
      <div class="auth-success" role="status">
        {t("invite.signInAgain", { organization: invitation?.organization_name })}
      </div>
      <Button size="lg" class="w-full" onclick={logout}>{t("auth.signin")}</Button>
    {:else if invitation}
      <div class="invite-details">
        <p>
          {invitation.invited_by
            ? t("invite.invitedBy", { name: invitation.invited_by, organization: invitation.organization_name })
            : t("invite.invited", { organization: invitation.organization_name })}
        </p>
        <p>{t("invite.role", { role: t(`organizationMembers.${invitation.role}`) })}</p>
        <p>{t("invite.sentTo", { email: invitation.email, date: formatDate(invitation.expires_at) })}</p>
      </div>

      {#if view === "signedOut"}
        <p class="invite-details">{t("invite.signInFirst")}</p>
        <Button size="lg" class="w-full" onclick={() => goto("/auth/signin")}>{t("auth.signin")}</Button>
        <Button size="lg" variant="ghost" class="mt-2 w-full" onclick={() => goto("/auth/signup")}>
          {t("auth.createAccount")}
        </Button>
      {:else if view === "mismatch"}
        <div class="auth-error" role="alert">{t("invite.mismatch", { email: userEmail })}</div>
        <Button size="lg" class="w-full" onclick={signOut}>{t("auth.signout")}</Button>
        <Button size="lg" variant="ghost" class="mt-2 w-full" onclick={openApp}>{t("invite.openApp")}</Button>
      {:else}
        {#if acceptFailed}
          <div class="auth-error" role="alert">{t("invite.acceptError")}</div>
        {/if}
        <Button size="lg" class="w-full" loading={isAccepting} onclick={accept}>{t("invite.accept")}</Button>
      {/if}
    {/if}
  </div>
</div>

<style>
  .invite-details {
    margin-bottom: var(--space-16);
    font-size: var(--font-size-13);
    line-height: var(--line-height-20);
    overflow-wrap: anywhere;
  }
</style>
