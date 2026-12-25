<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import { takeFragment } from "@/utils/fragment";
  import { pageAfterSignIn } from "@/utils/invitation";
  import { takeOAuthStart } from "@/utils/oauth";
  import Button from "@/components/ui/Button.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";

  // The server comes back here from Google and GitHub. A pair that this tab has not asked for is
  // refused, and the present session stays.
  const tokens = takeFragment();
  const accessToken = tokens.get("access_token");
  const refreshToken = tokens.get("refresh_token");
  const started = takeOAuthStart();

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

<div class="auth-page">
  <div class="auth-card">
    <div class="auth-header">
      <span class="auth-mark">
        <SvgIcon name="logo" width="26" height="26" />
      </span>
      <h1 class="auth-title">goSign</h1>
    </div>

    {#if started && accessToken && refreshToken}
      <p class="auth-subtitle" role="status">{t("auth.callbackLoading")}</p>
    {:else}
      <div class="auth-error" role="alert">{t("auth.callbackFailed")}</div>
      <Button size="lg" class="w-full" onclick={() => goto("/auth/signin")}>{t("auth.signin")}</Button>
    {/if}
  </div>
</div>
