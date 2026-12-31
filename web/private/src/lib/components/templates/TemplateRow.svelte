<script lang="ts">
  import { goto } from "$app/navigation";
  import { d, t } from "@/i18n/index.svelte";
  import type { Template } from "@/models";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import Swipe from "@/ui/Swipe.svelte";
  import { dragTemplate } from "./drag";
  import { categoryName, signerSteps, toneOf } from "./view";

  interface Props {
    template: Template;
    /** Shown by a search, which looks through every folder */
    folderName?: string;
    canCreate: boolean;
    onopen: () => void;
    onfavorite: () => void;
  }

  let { template, folderName, canCreate, onopen, onfavorite }: Props = $props();

  const signers = $derived(template.submitter_count ?? 0);
  const sendHref = $derived(`/documents/new?template=${template.id}`);
</script>

<li draggable={canCreate} ondragstart={(event) => dragTemplate(event, template.id)}>
  <span class="mark" data-tone={toneOf(template.category)}></span>
  <button
    type="button"
    class="star"
    aria-pressed={template.is_favorite}
    aria-label="{t(template.is_favorite ? 'templates.removeFavorite' : 'templates.addFavorite')}: {template.name}"
    onclick={onfavorite}
  >
    {template.is_favorite ? "★" : "☆"}
  </button>
  <div class="title">
    <h2>
      <button type="button" id="template-{template.id}" aria-expanded="false" onclick={onopen}>{template.name}</button>
    </h2>
    <small>{[categoryName(template.category), folderName].filter(Boolean).join(" · ")}</small>
  </div>
  <div class="signers">
    {#if signers}
      <InkLine steps={signerSteps(signers)} size="row" label="" />
    {/if}
    <small>{t("library.signers", { count: signers })}</small>
  </div>
  <small class="date">{d(template.created_at)}</small>
  {#if canCreate}
    <div class="actions">
      <Button kind="small" href={sendHref}>{t("library.send")}</Button>
      <span class="editor">
        <Button kind="small" href="/templates/{template.id}/edit">{t("library.editorShort")}</Button>
      </span>
    </div>
  {/if}
  <Swipe label={canCreate ? t("library.send") : undefined} onswipe={() => void goto(sendHref)} />
</li>

<style>
  li {
    display: grid;
    grid-template-columns: 8px 44px minmax(0, 1fr) 150px 96px minmax(0, auto);
    grid-template-areas: "mark star title signers date actions";
    gap: 0 12px;
    align-items: center;
    min-height: 60px;
    padding-right: var(--gutter);
    border-top: 1px solid var(--line);
  }
  li:hover {
    background: var(--hover);
  }
  .mark {
    grid-area: mark;
    align-self: stretch;
    background: var(--band);
  }
  .star {
    grid-area: star;
    width: 44px;
    height: 44px;
    font-size: 22px;
  }
  button {
    padding: 0;
    border: 0;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  .title {
    grid-area: title;
    min-width: 0;
    padding-block: 6px;
  }
  h2 {
    font-size: 26px;
  }
  h2 button {
    max-width: 100%;
    min-height: 32px;
    font: inherit;
    letter-spacing: inherit;
    text-align: left;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    font-size: 13px;
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
  .signers {
    grid-area: signers;
    min-width: 0;
  }
  .date {
    grid-area: date;
  }
  .actions {
    grid-area: actions;
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 12px 8px;
  }

  @media (max-width: 767.98px) {
    li {
      grid-template-columns: 8px 44px minmax(0, 1fr) auto;
      grid-template-areas:
        "mark star title actions"
        "mark . signers signers";
      padding-bottom: 8px;
    }
    .date,
    .editor {
      display: none;
    }
  }
</style>
