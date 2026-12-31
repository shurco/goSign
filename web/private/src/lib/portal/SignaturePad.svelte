<!-- A signature or initials: drawn, typed or uploaded, as the field allows. -->
<script lang="ts">
  import { onMount } from "svelte";
  import type { Field, SignMethod } from "@/editor/form";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import TextField from "@/ui/Field.svelte";
  import DrawPad from "./DrawPad.svelte";
  import FileAnswer from "./inputs/FileAnswer.svelte";
  import { methodsOf, type Signing } from "./signing";
  import { DOT_LENGTH, isRealStroke, lengthInPixels, toPng, typedPng, type Strokes } from "./stroke";

  interface Props {
    field: Field;
    signing: Signing;
    value: unknown;
    onvalue: (picture: string) => void;
  }

  let { field, signing, value, onvalue }: Props = $props();

  let erased = $state.raw<Strokes | null>(null);

  const kind = $derived(field.type === "initials" ? "initials" : "signature");
  const options = $derived(methodsOf(field).map((method) => ({ value: method, label: names(method) })));
  const length = $derived(lengthInPixels(signing.strokes));
  const short = $derived(signing.method === "drawn" && signing.tries > 0 && !value && signing.strokes.lines.length > 0);

  function names(method: SignMethod): string {
    const all = {
      drawn: t("portal.signature.drawn"),
      typed: t("portal.signature.typed"),
      upload: t("portal.signature.upload")
    };
    return all[method];
  }

  function finish(): void {
    onvalue(isRealStroke(signing.strokes, kind) ? toPng(signing.strokes) : "");
  }

  function draw(strokes: Strokes): void {
    signing.strokes = strokes;
    erased = null;
  }

  function redraw(strokes: Strokes): void {
    draw(strokes);
    finish();
  }

  async function type(text: string): Promise<void> {
    signing.typed = text;
    const picture = text.trim() ? await typedPng(text.trim()) : "";
    // A later keystroke or another way has the word now
    if (signing.typed === text && signing.method === "typed") {
      onvalue(picture);
    }
  }

  function choose(method: SignMethod): void {
    signing.method = method;
    if (method === "drawn") {
      finish();
    } else if (method === "typed") {
      onvalue("");
      void type(signing.typed);
    } else {
      onvalue(signing.upload);
    }
  }

  function erase(): void {
    const old = signing.strokes;
    redraw({ width: old.width, lines: [] });
    signing.tries = 0;
    erased = old;
  }

  onMount(() => {
    // The name that stands in the field is an answer as it is
    if (signing.method === "typed" && !value) {
      void type(signing.typed);
    }
  });
</script>

<div class="top">
  {#if options.length > 1}
    <Choice {options} label={t("portal.signature.way")} bind:value={() => signing.method, choose} />
  {/if}
  {#if signing.method === "drawn" && signing.strokes.lines.length}
    <Button kind="link" onclick={erase}>{t("portal.signature.erase")}</Button>
  {:else if signing.method === "drawn" && erased}
    <Button kind="link" onclick={() => redraw(erased!)}>{t("portal.signature.restore")}</Button>
  {/if}
</div>

{#if signing.method === "drawn"}
  <DrawPad strokes={signing.strokes} onchange={draw} onend={finish} />
{:else if signing.method === "typed"}
  <TextField label={t("portal.signature.name")} bind:value={() => signing.typed, type} />
  <p class="typed" aria-hidden="true">{signing.typed}</p>
{:else}
  <FileAnswer
    {field}
    {value}
    onfile={() => {}}
    onvalue={(picture) => {
      signing.upload = picture;
      onvalue(picture);
    }}
  />
{/if}

{#if short}
  <p role="alert">{length < DOT_LENGTH ? t("portal.signature.dot") : t("portal.signature.short")}</p>
  {#if signing.tries > 1 && length >= DOT_LENGTH}
    <div>
      <Button kind="small" onclick={() => onvalue(toPng(signing.strokes))}>{t("portal.signature.useAnyway")}</Button>
    </div>
  {/if}
{/if}

<style>
  .top {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  /* A phone has no room beside the choice: a link that comes and goes must not move the pad while
     one draws on it, so it lies over the corner of the pad */
  @media (max-width: 479.98px) {
    .top > :global(.button) {
      position: absolute;
      z-index: 1;
      top: 100%;
      right: 0;
    }
  }
  .typed {
    min-height: 80px;
    font: 56px/1.4 var(--font-signature);
    overflow-wrap: anywhere;
  }
</style>
