<!--
  The band of the overview: what to set up next, and the line of the steps. A user without a step
  of their own gets only the heading.
-->
<script lang="ts">
  import { useShell } from "@/composables/useShell.svelte";
  import { t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import type { InkStep } from "@/ui/ink";
  import type { SectionState } from "./status";

  /** The sections that are shown */
  let { items }: { items: SectionState[] } = $props();

  /** The sections that can be a step, in the order of the line */
  const ORDER = ["smtp", "storage", "brand", "team"];

  const steps = $derived(
    ORDER.flatMap((id) => items.filter((item) => item.id === id)).map(({ id, href, status }) => ({
      id,
      href,
      mark: typeof status === "object" ? status.mark : undefined
    }))
  );
  // A step without an answer is neither done nor the next one
  const next = $derived(steps.find((step) => step.mark && step.mark !== "ok"));
  const done = $derived(steps.filter((step) => step.mark === "ok").length);
  const tone = $derived.by(() => {
    if (next) {
      // Without mail nothing reaches the signers
      return next.id === "smtp" ? "red" : "yellow";
    }
    return steps.length && done === steps.length ? "mint" : "plain";
  });
  const title = $derived.by(() => {
    if (next) {
      return t(`prefs.next.${next.id}.title`);
    }
    return tone === "mint" ? t("prefs.allSet") : t("shell.settings");
  });

  const line = $derived<InkStep[]>(
    steps.map((step) => ({
      label: t(`prefs.sections.${step.id}`),
      state: step.mark === "ok" ? "done" : step.id === next?.id ? "next" : "waiting"
    }))
  );

  useShell(() => ({ tone, action: null }));
</script>

<Band {tone}>
  <div class="top">
    <h1>{title}</h1>
    {#if next}
      <Button href={next.href}>{t(`prefs.next.${next.id}.action`)}</Button>
    {/if}
  </div>
  {#if steps.length}
    <div class="line">
      <InkLine
        steps={line}
        size="band"
        label={[t("prefs.stepsDone", { done, total: steps.length }), ...(next ? [title] : [])].join(". ")}
      />
    </div>
  {/if}
</Band>

<style>
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 24px;
    padding-block: 8px 14px;
  }
  h1 {
    flex: 1 1 auto;
    font-size: 104px;
  }
  .line {
    margin-inline: calc(-1 * var(--gutter));
    padding-bottom: 18px;
  }

  @media (max-width: 767.98px) {
    h1 {
      flex-basis: 100%;
      font-size: 56px;
    }
  }
</style>
