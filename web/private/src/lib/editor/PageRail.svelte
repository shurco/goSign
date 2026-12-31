<!-- The small pages on the left, with marks where the fields stand -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { movePage, renamePage } from "./commands/pages";
  import type { Files } from "./files.svelte";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";
  import PageThumb from "./PageThumb.svelte";

  interface Props {
    editor: Editor;
    screen: Screen;
    files: Files;
    /** Without it the pages can only be looked at */
    onfile?: (file: File) => void;
    onremove?: (pageId: string) => void;
    uploading?: boolean;
  }

  let { editor, screen, files, onfile, onremove, uploading = false }: Props = $props();
  const pages = $derived(editor.form.pages);
</script>

<nav class="rail" aria-label={t("layout.pages")}>
  <ol>
    {#each pages as page, index (page.id)}
      <li>
        <div class="sheet">
          <button
            type="button"
            class="open"
            aria-label={t("layout.page", { number: index + 1 })}
            aria-current={screen.currentPage === page.id ? "page" : undefined}
            onclick={() => editor.show({ pageId: page.id })}
          >
            <PageThumb form={editor.form} {page} {files} />
          </button>
          {#if onremove}
            <span class="tools">
              <button
                type="button"
                aria-label={t("layout.removePage", { number: index + 1 })}
                disabled={pages.length < 2}
                onclick={() => onremove(page.id)}
              >
                <Icon name="x" size={16} />
              </button>
              <button
                type="button"
                aria-label={t("layout.pageUp", { number: index + 1 })}
                disabled={index === 0}
                onclick={() => editor.run(movePage(page.id, -1))}
              >
                <Icon name="chevron-up" size={16} />
              </button>
              <button
                type="button"
                aria-label={t("layout.pageDown", { number: index + 1 })}
                disabled={index === pages.length - 1}
                onclick={() => editor.run(movePage(page.id, 1))}
              >
                <Icon name="chevron-down" size={16} />
              </button>
            </span>
          {/if}
        </div>
        {#if onremove}
          <input
            aria-label={t("layout.pageName", { number: index + 1 })}
            value={page.name}
            maxlength="100"
            placeholder={t("layout.page", { number: index + 1 })}
            oninput={(event) =>
              editor.run(renamePage(page.id, event.currentTarget.value), { merge: { key: `page:${page.id}` } })}
            onblur={() => editor.seal()}
          />
        {:else}
          <span>{page.name || t("layout.page", { number: index + 1 })}</span>
        {/if}
      </li>
    {/each}
  </ol>
  {#if onfile}
    <div class="add">
      <FileDrop
        accept=".pdf"
        label={uploading ? t("templates.uploading") : t("layout.addPages")}
        {onfile}
        disabled={uploading}
      />
    </div>
  {/if}
</nav>

<style>
  .rail {
    flex: none;
    width: 128px;
    overflow-y: auto;
    padding: 10px;
    box-sizing: border-box;
    text-align: center;
  }
  ol {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .sheet {
    position: relative;
  }
  .open {
    display: block;
    width: 100%;
    padding: 0;
    border: 3px solid transparent;
    border-radius: 6px;
    background: var(--paper);
    cursor: pointer;
  }
  .open[aria-current] {
    border-color: var(--ink);
  }
  .tools {
    position: absolute;
    top: 6px;
    right: 6px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    opacity: 0;
  }
  .sheet:hover .tools,
  .sheet:focus-within .tools {
    opacity: 1;
  }
  .tools button {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: 6px;
    color: var(--paper);
    background: var(--ink);
    cursor: pointer;
  }
  .tools button:disabled {
    opacity: 0.4;
  }
  input {
    box-sizing: border-box;
    width: 100%;
    border: 1px solid transparent;
    border-radius: 6px;
    font: 400 13px/1.4 var(--font-text);
    text-align: center;
    color: var(--ink);
    background: transparent;
  }
  input:hover,
  input:focus {
    border-color: var(--ink);
  }
  span {
    font-size: 13px;
  }
  .add {
    margin-top: 12px;
  }
  .add :global(label) {
    font-size: 18px;
    border-width: 2px;
    padding: 8px;
  }
  @media (hover: none) {
    .tools {
      opacity: 1;
    }
  }
</style>
