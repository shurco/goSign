<script lang="ts">
  import { goto } from "$app/navigation";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import { authErrorText } from "@/components/auth/errors";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import type { InkStep } from "@/ui/ink";
  import { takeFragment } from "@/utils/fragment";

  interface Props {
    /** Takes the token from the link. */
    endpoint: string;
    title: string;
    text: string;
    action: string;
    doneTitle: string;
    done: string;
    /** What to do when the link does not work any more */
    again?: string;
    /** The way to the address that the link confirms */
    steps: (confirmed: boolean) => InkStep[];
  }

  let { endpoint, title, text, action, doneTitle, done, again, steps }: Props = $props();

  // Only the button uses the link up: a mail scanner opens the page, but presses nothing.
  const token = takeFragment().get("token") ?? "";

  type View = "question" | "incomplete" | "expired" | "taken" | "done";

  let view = $state<View>(token ? "question" : "incomplete");
  let problem = $state("");
  let isSending = $state(false);

  const refusals: Record<string, { view: View; text: string }> = {
    token_invalid: { view: "expired", text: "auth.linkInvalid" },
    validation_failed: { view: "incomplete", text: "auth.linkIncomplete" },
    email_taken: { view: "taken", text: "auth.changeEmailTaken" }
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
        view = refusal.view;
      } else {
        problem = authErrorText(error);
      }
    } finally {
      isSending = false;
    }
  }

  const refused = $derived(Object.values(refusals).find((refusal) => refusal.view === view));
</script>

<!-- Another link pasted into this tab changes only the fragment, and the page would not notice. -->
<svelte:window onhashchange={() => window.location.reload()} />

<AuthScreen
  tone={view === "question" ? "lilac" : view === "done" ? "mint" : "red"}
  title={view === "done" ? doneTitle : view === "expired" ? t("account.linkExpiredTitle") : title}
  large
  lead={view === "question" ? text : view === "expired" ? again : undefined}
  status={view === "done" ? done : ""}
  error={refused ? t(refused.text) : problem}
  steps={view === "done" || view === "expired" ? steps(view === "done") : undefined}
>
  {#snippet footer()}
    {#if view === "question"}
      <Button busy={isSending} onclick={send}>{action}</Button>
    {:else}
      <Button onclick={() => goto("/auth/signin")}>{t("auth.signin")}</Button>
    {/if}
  {/snippet}
</AuthScreen>
