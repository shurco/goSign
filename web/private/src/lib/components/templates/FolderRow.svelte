<script lang="ts">
  import { tick } from "svelte";
  import { d, t } from "@/i18n/index.svelte";
  import type { TemplateFolder } from "@/models";
  import Button from "@/ui/Button.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { templateDrop } from "./drag";
  import FolderNameForm from "./FolderNameForm.svelte";

  interface Props {
    folder: TemplateFolder;
    /** How many templates are in it */
    count: number;
    href: string;
    canCreate: boolean;
    onrename: (name: string) => Promise<boolean>;
    ondelete: () => void;
    /** A template was dragged here */
    ondroptemplate: (id: string) => void;
  }

  let { folder, count, href, canCreate, onrename, ondelete, ondroptemplate }: Props = $props();

  let renaming = $state(false);
  let row: HTMLElement;

  async function closeForm(): Promise<void> {
    renaming = false;
    await tick();
    row.querySelector<HTMLElement>(".actions button")?.focus();
  }
</script>

<li bind:this={row} {@attach canCreate && templateDrop(ondroptemplate)}>
  {#if renaming}
    <FolderNameForm initial={folder.name} onsave={onrename} onclose={closeForm} />
  {:else}
    <Icon name="folder" />
    <h2><a {href}>{folder.name}</a></h2>
    <small>{t("library.templates", { count })}</small>
    <small class="date">{d(folder.created_at)}</small>
    {#if canCreate}
      <div class="actions">
        <Button kind="small" onclick={() => (renaming = true)}>{t("library.rename")}</Button>
        <Button kind="small" onclick={ondelete}>{t("common.delete")}</Button>
      </div>
    {/if}
  {/if}
</li>

<style>
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 14px;
    min-height: 60px;
    padding: 4px var(--gutter) 4px 20px;
    border-top: 1px solid var(--line);
    color: var(--on-band);
  }
  li:hover {
    background: var(--hover);
  }
  li:global([data-over]) {
    --on-band: var(--paper);
    --on-band-flip: var(--ink);
    --text-2: var(--paper);
    background: var(--ink);
  }
  h2 {
    flex: 1;
    min-width: 120px;
    font-size: 26px;
  }
  a {
    display: inline-block;
    padding-block: 8px;
    text-decoration: none;
  }
  small {
    font-size: 13px;
    color: var(--text-2);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 8px;
    padding-block: 6px;
  }

  @media (max-width: 767.98px) {
    .date {
      display: none;
    }
  }
</style>
