<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { handBackFromProvider } from "@/components/auth/handoff";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import { authErrorText } from "@/components/auth/errors";
  import { t } from "@/i18n/index.svelte";
  import type { AuthMethods } from "@/models";
  import { apiGet, apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import { startSession } from "@/utils/auth";
  import { takeFragment } from "@/utils/fragment";
  import { pageAfterSignIn } from "@/utils/invitation";
  import { takeRedirect } from "@/utils/oidc";

  // The server comes back here from the sign-in provider with a code, or with why it has none. The
  // code works only in the browser that has started the sign-in: the server checks its cookie.
  const returned = takeFragment();
  const code = returned.get("code");
  const error = returned.get("error");
  /** The number to give the administrator, who finds the reason in the log by it */
  const request = /^[A-Z0-9]{4,40}$/.exec(returned.get("request") ?? "")?.[0];

  let view = $state<"working" | "failed" | "invitation">(
    error === "invitation_required" ? "invitation" : code ? "working" : "failed"
  );
  /** The name of the provider in the texts */
  let label = $state("OIDC");
  /** Why the server has refused the code */
  let refused = $state("");

  /** Goes to the sign-in page with what it needs to say or ask */
  async function toSignIn(handoff: { challenge?: string; problem?: string }): Promise<void> {
    handBackFromProvider(handoff);
    const redirect = takeRedirect();
    const address = redirect ? `/auth/signin?redirect=${encodeURIComponent(redirect)}` : "/auth/signin";
    await goto(address, { replaceState: true });
  }

  async function exchange(): Promise<void> {
    try {
      const { data } = await apiPost("/auth/oidc/exchange", { code });
      if (data.two_factor) {
        await toSignIn({ challenge: data.challenge });
        return;
      }
      startSession(data.access_token);
      await goto(pageAfterSignIn(takeRedirect()), { replaceState: true });
    } catch (failure) {
      refused = authErrorText(failure);
      view = "failed";
    }
  }

  onMount(async () => {
    if (code) {
      void exchange();
    }
    try {
      label = (await apiGet<AuthMethods>("/auth/methods")).data.oidc?.label ?? label;
    } catch (failure) {
      console.error("Failed to ask for the name of the provider:", failure);
    }
    if (error === "email_unverified") {
      await toSignIn({ problem: t("oidc.emailUnverified", { label }) });
    }
  });

  const failedText = $derived(
    [refused || t("oidc.failed", { label }), request ? t("oidc.requestNumber", { request }) : ""]
      .filter(Boolean)
      .join(" ")
  );
  const screens = {
    working: { tone: "lilac", title: "oidc.entering" },
    failed: { tone: "red", title: "oidc.failedTitle" },
    invitation: { tone: "yellow", title: "oidc.invitationTitle" }
  } as const;
</script>

<AuthScreen
  tone={screens[view].tone}
  title={t(screens[view].title)}
  large={view !== "working"}
  lead={view === "invitation" ? t("oidc.invitationText") : undefined}
  status={view === "working" ? t("oidc.checking", { label }) : ""}
  error={view === "failed" ? failedText : ""}
>
  {#snippet footer()}
    {#if view !== "working"}
      <Button onclick={() => goto("/auth/signin")}>{t("oidc.toSignIn")}</Button>
    {/if}
  {/snippet}
</AuthScreen>
