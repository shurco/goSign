<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import { takeFragment } from "@/utils/fragment";
  import { pageAfterSignIn } from "@/utils/invitation";
  import { takeOAuthStart } from "@/utils/oauth";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import Button from "@/ui/Button.svelte";

  // The server comes back here from Google and GitHub. A pair that this tab has not asked for is
  // refused, and the present session stays.
  const tokens = takeFragment();
  const accessToken = tokens.get("access_token");
  const refreshToken = tokens.get("refresh_token");
  const started = takeOAuthStart();
  const accepted = Boolean(started && accessToken && refreshToken);

  onMount(() => {
    if (started && accessToken && refreshToken) {
      localStorage.setItem("access_token", accessToken);
      localStorage.setItem("refresh_token", refreshToken);
      void goto(pageAfterSignIn(), { replaceState: true });
    }
  });
</script>

<!-- Tokens pasted into this tab change only the fragment: without a reload they would stay in the address. -->
<svelte:window onhashchange={() => window.location.reload()} />

<AuthScreen
  tone={accepted ? "lilac" : "red"}
  title={t("auth.signin")}
  status={accepted ? t("auth.callbackLoading") : ""}
  error={accepted ? "" : t("auth.callbackFailed")}
>
  {#snippet footer()}
    {#if !accepted}
      <Button onclick={() => goto("/auth/signin")}>{t("auth.signin")}</Button>
    {/if}
  {/snippet}
</AuthScreen>
