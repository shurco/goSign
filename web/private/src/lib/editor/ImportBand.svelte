<!-- What an upload has given: a band under the header, with the tags that have not become fields -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { removeFoundWithNotice } from "./actions";
  import type { ImportNote, Imports } from "./import-note.svelte";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";

  let { editor, screen, imports }: { editor: Editor; screen: Screen; imports: Imports } = $props();

  const note = $derived(imports.note);
  /** The wrong tags with their reasons and the numbers of their pages as the template has them now */
  const problems = $derived(
    (note?.summary.problems ?? []).map((problem) => ({
      problem,
      reason: t(`importNote.codes.${problem.code}`),
      number: editor.form.pages.findIndex((page) => page.id === problem.page_id) + 1
    }))
  );
  /** Each upload starts folded */
  let opened = $derived.by(() => {
    void note;
    return false;
  });

  function headline({ summary, repeated }: ImportNote): string {
    const { form_fields: form, tag_fields: tags } = summary;
    const count = form + tags;
    if (repeated) {
      return t("importNote.repeated");
    }
    if (!count) {
      return t("importNote.nothing");
    }
    if (form && tags) {
      return t("importNote.found", { count, form, tags });
    }
    return t(form ? "importNote.foundForm" : "importNote.foundTags", { count });
  }
</script>

{#if note}
  <Band tone="yellow">
    <div class="note">
      <div class="head">
        <p role="status">{headline(note)}</p>
        {#if problems.length}
          <Button kind="small" aria-expanded={opened} onclick={() => (opened = !opened)}>
            {opened ? t("importNote.fold") : t("importNote.problems", { count: problems.length })}
          </Button>
        {/if}
        {#if imports.found.length}
          <Button kind="small" onclick={() => removeFoundWithNotice(editor, screen, imports.found)}>
            {t("importNote.remove")}
          </Button>
        {/if}
        <button type="button" class="close" aria-label={t("importNote.close")} onclick={imports.dismiss}>
          <Icon name="x" size={20} />
        </button>
      </div>
      {#if opened}
        <div class="more">
          <ul>
            {#each problems as { problem, reason, number }, index (index)}
              <li>
                <div>
                  {#if problem.text}<code translate="no">{problem.text}</code><br />{/if}
                  {reason}
                </div>
                {#if number}
                  <Button
                    kind="link"
                    aria-label={t("importNote.show", { page: number, reason })}
                    onclick={() => imports.mark(problem)}
                  >
                    {t("importNote.page", { page: number })}
                  </Button>
                {/if}
              </li>
            {/each}
          </ul>
          {#if note.summary.form_fields && !note.repeated}
            <p>{t("importNote.assigned", { name: editor.form.roles[0].name })}</p>
          {/if}
        </div>
      {/if}
    </div>
  </Band>
{/if}

<style>
  .note {
    padding-block: 8px;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  p {
    margin: 0;
    font-weight: 600;
  }
  .head p {
    flex: 1 1 300px;
  }
  /* The cross stays beside the headline, the buttons go under both */
  @media (max-width: 479.98px) {
    .head p {
      flex-basis: calc(100% - 56px);
    }
    .head :global(.button) {
      order: 1;
    }
  }
  .close {
    display: grid;
    flex: none;
    place-items: center;
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  /* A long list does not push the document off the screen */
  .more {
    max-width: 760px;
    max-height: 30vh;
    overflow-y: auto;
  }
  ul {
    margin: 8px 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding-block: 6px;
    border-top: 1px solid var(--on-band);
    overflow-wrap: anywhere;
  }
  li :global(.button) {
    flex: none;
  }
</style>
