<!-- Sending a document. The address names what it starts from: ?template=, ?draft= or ?from= a document. -->
<script lang="ts">
  import { untrack } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import { loadSource, type Source } from "@/components/documents/send-source";
  import SendForm from "@/components/documents/SendForm.svelte";
  import NoAccess from "@/components/shell/NoAccess.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, loadErrorText } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import { can } from "@/utils/can";

  const currentUser = useCurrentUser();
  // The deadline of a draft is a day in the zone of the organization, so the profile comes first
  const zone = $derived(currentUser.organization ? currentUser.organization.timezone || "UTC" : "");
  const denied = $derived(!!currentUser.profile && !can("document.write"));

  let source = $state.raw<Source | null>(null);
  let missing = $state(false);
  let failure = $state("");

  // Only the answer to the last question is shown
  let turn = 0;

  async function load(): Promise<void> {
    const own = ++turn;
    source = null;
    missing = false;
    failure = "";
    try {
      const next = await loadSource(page.url.searchParams, zone);
      if (own !== turn) {
        return;
      }
      if ("sent" in next) {
        await goto(`/documents/${next.sent}`, { replaceState: true });
      } else {
        source = next;
      }
    } catch (error) {
      if (own !== turn) {
        return;
      }
      console.error("Failed to open the send page:", error);
      missing = error instanceof ApiError && error.status === 404;
      failure = missing ? "" : loadErrorText(error);
    }
  }

  $effect(() => {
    void page.url.search;
    if (zone && !denied) {
      untrack(() => void load());
    }
  });

  useShell(() => ({
    tone: "lilac",
    action: null,
    back: { href: "/documents", label: t("shell.documents") },
    // The buttons that send take its place
    dock: false
  }));
</script>

<svelte:head>
  <title>{t("send.title")} · Firmisto</title>
</svelte:head>

<div class="ui">
  {#if denied}
    <NoAccess title={t("send.noAccess")}>
      <Button href="/documents">{t("shell.error.toDocuments")}</Button>
    </NoAccess>
  {:else if missing}
    <div class="note">
      <h1>{t("shell.error.notFound")}</h1>
      <p>{t("shell.error.notFoundText")}</p>
      <Button href="/documents">{t("shell.error.toDocuments")}</Button>
    </div>
  {:else if failure || (!source && currentUser.loadFailed)}
    <div class="note">
      <p role="alert">{failure || t("errors.loadFailed")}</p>
      <Button kind="small" onclick={() => (zone ? load() : currentUser.loadUserData())}>{t("docs.retry")}</Button>
    </div>
  {:else if !source}
    <p class="note">{t("common.loading")}</p>
  {:else}
    {#key source}
      <SendForm {source} />
    {/key}
  {/if}
</div>

<style>
  .note {
    margin: 0;
    padding: 20px var(--gutter);
  }
  .note h1 {
    margin: 0 0 12px;
  }
  .note p {
    margin: 12px 0;
  }
</style>
