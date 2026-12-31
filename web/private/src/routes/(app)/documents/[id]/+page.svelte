<!-- A document: who has signed, what has happened, and what can be done with it. -->
<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { page } from "$app/state";
  import DetailActions from "@/components/documents/DetailActions.svelte";
  import { fetchDetail, localTime, nextReminder, toItem } from "@/components/documents/detail";
  import { inkSteps, stateWords } from "@/components/documents/documents";
  import EventLine from "@/components/documents/EventLine.svelte";
  import SignerRow from "@/components/documents/SignerRow.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { getLocale, t } from "@/i18n/index.svelte";
  import { ApiError, loadErrorText } from "@/services/api";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { documentTone, myTurn } from "@/utils/status";
  import { formatDay, formatMoment } from "@/utils/time";

  const REFRESH_MS = 30_000;

  const currentUser = useCurrentUser();
  const id = $derived(page.params.id!);

  let loaded = $state.raw<Awaited<ReturnType<typeof fetchDetail>> | null>(null);
  let missing = $state(false);
  let failure = $state("");
  let now = $state(Date.now());

  // Only the answer to the last question is shown, whatever comes back first
  let turn = 0;

  async function load(): Promise<void> {
    const own = ++turn;
    try {
      const next = await fetchDetail(id);
      if (own === turn) {
        loaded = next;
        now = Date.now();
        failure = "";
      }
    } catch (error) {
      if (own !== turn) {
        return;
      }
      console.error("Failed to load a document:", error);
      if (error instanceof ApiError && error.status === 404) {
        loaded = null;
        missing = true;
      } else if (!loaded) {
        // A page that is on the screen stays there when it cannot be read again
        failure = loadErrorText(error);
      }
    }
  }

  $effect(() => {
    void id;
    untrack(() => {
      loaded = null;
      missing = false;
      failure = "";
      void load();
    });
  });

  onMount(() => {
    const refresh = () => {
      if (document.visibilityState === "visible" && !missing) {
        void load();
      }
    };
    const timer = setInterval(refresh, REFRESH_MS);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
    };
  });

  const doc = $derived(loaded?.doc);
  const journal = $derived(loaded?.journal);
  const item = $derived(loaded && toItem(loaded.doc, loaded.journal, currentUser.userData?.email ?? ""));
  const tone = $derived(item ? documentTone(item, now) : "plain");
  const time = $derived(localTime(getLocale()));
  const signed = $derived(doc?.signers.filter((s) => s.state === "signed").length ?? 0);
  // Only where "Remind" is the action on the screen
  const remindAt = $derived(
    loaded && item && currentUser.canCreate && !myTurn(item) ? nextReminder(loaded.doc, loaded.journal, now) : null
  );

  // A viewer has something to do only with a document that everybody has signed
  const hasBar = $derived(!!doc && (currentUser.canCreate || doc.status === "completed"));

  useShell(() => ({
    tone,
    back: { href: "/documents", label: t("shell.documents") },
    // The bar of actions takes its place at the bottom
    dock: !hasBar
  }));
</script>

<svelte:head>
  <title>{doc?.title ?? t("docs.title")} · goSign</title>
</svelte:head>

<div class="ui document">
  {#if missing}
    <div class="note">
      <h1>{t("shell.error.notFound")}</h1>
      <p>{t("shell.error.notFoundText")}</p>
      <Button href="/documents">{t("shell.error.toDocuments")}</Button>
    </div>
  {:else if failure}
    <div class="note">
      <p role="alert">{failure}</p>
      <Button kind="small" onclick={load}>{t("docs.retry")}</Button>
    </div>
  {:else if !doc || !journal || !item}
    <p class="note">{t("common.loading")}</p>
  {:else}
    <Band {tone}>
      <div class="head">
        <p class="all"><a href="/documents">{t("docs.allDocuments")}</a></p>
        <h1>{doc.title}</h1>
        <p class="count">{t("history.progress", { done: signed, total: doc.signers.length })}</p>
        <p>
          <strong>{stateWords(item, now)}</strong>
          {#if doc.expires_at && doc.status === "sent"}{t("docs.due", { date: formatDay(doc.expires_at) })}{/if}
        </p>
      </div>
      {#if item.signers.length}
        <div class="line">
          <InkLine steps={inkSteps(item)} size="hero" />
        </div>
      {/if}
    </Band>

    <div class="columns">
      <section class="signers">
        <h2>{t("history.signers")}</h2>
        <ol>
          {#each doc.signers as signer, i (signer.id)}
            <SignerRow
              {doc}
              {signer}
              number={i + 1}
              me={item.signers[i].is_me}
              canWrite={currentUser.canCreate}
              time={time.format}
              onchange={load}
            />
          {/each}
        </ol>
      </section>
      <section class="history">
        <h2>{t("history.title")}</h2>
        <ul>
          {#each journal.items.toReversed() as event (event.seq)}
            <EventLine {event} signers={doc.signers} time={time.format} />
          {/each}
        </ul>
        <p class="small">{t("docs.feed.timeZone", { zone: time.zone })}</p>
        <p class={["chain", { broken: !journal.chain.ok }]}>
          {journal.chain.ok ? t("history.chainOk") : t("history.chainBroken", { seq: journal.chain.broken_at })}
        </p>
      </section>
    </div>

    {#if hasBar}
      <div class="bar">
        {#if remindAt}
          <p class="small">{t("history.remindAfter", { time: formatMoment(remindAt.toISOString()) })}</p>
        {/if}
        <DetailActions
          {doc}
          {item}
          journal={journal.items}
          canWrite={currentUser.canCreate}
          tooSoon={!!remindAt}
          onchange={load}
        />
      </div>
    {/if}
  {/if}
</div>

<style>
  .document {
    display: flex;
    flex-direction: column;
    min-height: 100%;
  }
  .note {
    margin: 0;
    padding: 20px var(--gutter);
  }
  .note p {
    margin: 12px 0;
  }
  .head {
    padding-block: 8px 16px;
  }
  .head p {
    margin: 8px 0 0;
  }
  .all a {
    display: inline-block;
    padding-block: 11px;
  }
  h1 {
    font-size: clamp(52px, 9vw, 88px);
    overflow-wrap: anywhere;
  }
  .count {
    font: 600 25px/1.1 var(--font-display);
  }
  .line {
    margin-inline: calc(-1 * var(--gutter));
    padding-bottom: 20px;
  }
  .columns {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 330px);
    grid-template-areas: "history signers";
    align-items: start;
    gap: 34px;
    flex: 1;
    padding: 22px var(--gutter);
  }
  .signers {
    grid-area: signers;
  }
  .history {
    grid-area: history;
  }
  h2 {
    margin-bottom: 10px;
    font-size: 36px;
  }
  ul,
  ol {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .small {
    margin: 8px 0 0;
    font-size: 13px;
    color: var(--text-2);
  }
  .chain {
    margin: 8px 0 0;
    font-weight: 600;
  }
  .chain.broken {
    color: var(--error);
  }
  .bar {
    position: sticky;
    bottom: 0;
    padding: 12px var(--gutter) max(12px, env(safe-area-inset-bottom));
    border-top: 1px solid var(--line);
    background: var(--paper);
  }
  .bar p {
    margin: 0 0 8px;
  }

  @media (max-width: 959.98px) {
    .columns {
      grid-template-columns: minmax(0, 1fr);
      grid-template-areas: "signers" "history";
    }
  }
</style>
