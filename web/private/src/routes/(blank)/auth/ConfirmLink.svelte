<script lang="ts">
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost, refusalText } from "@/services/api";
  import { takeFragment } from "@/utils/fragment";
  import Button from "@/components/ui/Button.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";

  interface Props {
    /** Takes the token from the link. */
    endpoint: string;
    title: string;
    text: string;
    action: string;
    done: string;
  }

  let { endpoint, title, text, action, done }: Props = $props();

  // Only the button uses the link up: a mail scanner opens the page, but presses nothing.
  const token = takeFragment().get("token") ?? "";

  let view = $state<"question" | "refused" | "done">(token ? "question" : "refused");
  let problem = $state(token ? "" : t("auth.linkIncomplete"));
  let isSending = $state(false);

  const refusals: Record<string, string> = {
    token_invalid: "auth.linkInvalid",
    validation_failed: "auth.linkIncomplete",
    email_taken: "auth.changeEmailTaken"
  };

  async function send(): Promise<void> {
    isSending = true;
    problem = "";
    try {
      await apiPost(endpoint, { token });
      view = "done";
    } catch (error) {
      const refusal = error instanceof ApiError ? refusals[error.code ?? ""] : undefined;
      if (refusal) {
        view = "refused";
      }
      problem = refusal ? t(refusal) : refusalText(error, t("auth.linkFailed"));
    } finally {
      isSending = false;
    }
  }
</script>

<!-- Another link pasted into this tab changes only the fragment, and the page would not notice. -->
<svelte:window onhashchange={() => window.location.reload()} />

<div class="auth-page">
  <div class="auth-card">
    <div class="auth-header">
      <span class="auth-mark">
        <SvgIcon name="logo" width="26" height="26" />
      </span>
      <h1 class="auth-title">{title}</h1>
      {#if view === "question"}
        <p class="auth-subtitle">{text}</p>
      {/if}
    </div>

    {#if problem}
      <div class="auth-error" role="alert">{problem}</div>
    {/if}
    {#if view === "question"}
      <Button size="lg" class="w-full" loading={isSending} onclick={send}>{action}</Button>
    {:else}
      {#if view === "done"}
        <div class="auth-success" role="status">{done}</div>
      {/if}
      <Button size="lg" class="w-full" onclick={() => goto("/auth/signin")}>{t("auth.signin")}</Button>
    {/if}
  </div>
</div>
