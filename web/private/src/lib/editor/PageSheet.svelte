<!-- One page of the document and what lies on it -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import type { Files } from "./files.svelte";
  import type { Page } from "./form";

  interface Props {
    page: Page;
    number: number;
    width: number;
    files: Files;
    children?: Snippet;
  }

  let { page, number, width, files, children }: Props = $props();

  const picture = $derived(files.picture(page.file_id));
  /** The address that has failed, and how many times the user has asked again */
  let failed = $state("");
  let tries = $state(0);

  function fail(url: string): void {
    failed = url;
    files.refresh();
  }
</script>

<section
  class="sheet"
  data-page={page.id}
  aria-label={t("layout.page", { number })}
  style:width="{width}px"
  style:--point="{width / 595}px"
  style:height="{width * files.ratio(page.file_id)}px"
>
  {#if picture && failed !== picture.url}
    {#key tries}
      <img src={picture.url} alt="" loading="lazy" draggable="false" onerror={() => fail(picture.url)} />
    {/key}
  {:else}
    <div class="failed">
      <p>{t("layout.pageNotLoaded", { number })}</p>
      <Button
        kind="small"
        onclick={() => {
          failed = "";
          tries++;
          files.refresh();
        }}
      >
        {t("shell.error.retry")}
      </Button>
    </div>
  {/if}
  {@render children?.()}
</section>

<style>
  .sheet {
    position: relative;
    flex: none;
    margin-inline: auto;
    background: var(--paper);
    box-shadow: 0 1px 4px color-mix(in srgb, var(--ink) 20%, transparent);
  }
  img {
    display: block;
    width: 100%;
    height: 100%;
    user-select: none;
  }
  .failed {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    height: 100%;
  }
</style>
