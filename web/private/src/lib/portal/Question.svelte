<!-- One question on a screen. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import type { Field } from "@/editor/form";
  import { getLocale, t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import TextField from "@/ui/Field.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import type { InkStep } from "@/ui/ink";
  import type { PortalState } from "./state.svelte";
  import Screen from "./Screen.svelte";

  let { portal, field, sender, menu }: { portal: PortalState; field: Field; sender: string; menu: Snippet } = $props();

  const title = $derived(field.translations[getLocale()] || field.name);
  const at = $derived(portal.questions.findIndex((step) => step.key === field.id));
  const line = $derived(
    portal.questions.map((step, i): InkStep => ({
      label: step.key,
      state: i < at ? "done" : i === at ? "open" : "waiting"
    }))
  );
  const counter = $derived(t("portal.counter", { n: at + 1, total: portal.questions.length }));

  function submit(event: Event): void {
    event.preventDefault();
    portal.next();
  }
</script>

<Screen tone="red" {sender} {counter} {menu}>
  <InkLine steps={line} size="row" names={false} label="" />
  <h1>{title}</h1>
  <form id="question" onsubmit={submit} novalidate>
    <TextField
      label={title}
      bind:value={() => String(portal.values[field.id] ?? ""), (v) => (portal.values[field.id] = v)}
      ink
    />
  </form>
  {#if field.hint.title || field.hint.text}
    <p><strong>{field.hint.title}</strong> {field.hint.text}</p>
  {/if}
  {#snippet footer()}
    <Button kind="link" onclick={() => portal.back()}>{t("common.back")}</Button>
    {#if !field.required}
      <Button kind="link" onclick={() => portal.next()}>{t("portal.skip")}</Button>
    {/if}
    <Button type="submit" form="question">{t("portal.next")}</Button>
  {/snippet}
</Screen>
