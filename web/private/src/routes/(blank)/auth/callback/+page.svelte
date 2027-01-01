<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import { refreshSession } from "@/utils/auth";
  import { pageAfterSignIn } from "@/utils/invitation";
  import { takeOAuthStart } from "@/utils/oauth";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import Button from "@/ui/Button.svelte";

  // The server comes back here from Google and GitHub with the cookie of the session. A sign-in
  // that this tab has not asked for is not taken over.
  const started = takeOAuthStart();
  let failed = $state(!started);

  onMount(async () => {
    if (!started) {
      return;
    }
    if (await refreshSession()) {
      void goto(pageAfterSignIn(), { replaceState: true });
    } else {
      failed = true;
    }
  });
</script>

<AuthScreen
  tone={failed ? "red" : "lilac"}
  title={t("auth.signin")}
  status={failed ? "" : t("auth.callbackLoading")}
  error={failed ? t("auth.callbackFailed") : ""}
>
  {#snippet footer()}
    {#if failed}
      <Button onclick={() => goto("/auth/signin")}>{t("auth.signin")}</Button>
    {/if}
  {/snippet}
</AuthScreen>
