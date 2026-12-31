<!-- The open row of a template: its name, category and folder, and what can be done with it -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { Template } from "@/models";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import type { Library } from "./library.svelte";
  import NameInput from "./NameInput.svelte";
  import { categoryOptions, folderOf, signerSteps, toneOf } from "./view";

  interface Props {
    template: Template;
    library: Library;
    canCreate: boolean;
    onclose: () => void;
    /** A copy was made */
    oncopy: (id: string) => void;
  }

  let { template, library, canCreate, onclose, oncopy }: Props = $props();

  const signers = $derived(template.submitter_count ?? 0);
  const folders = $derived([
    { value: "", label: t("library.noFolder") },
    ...library.folders.map((folder) => ({ value: folder.id, label: folder.name }))
  ]);

  // What is typed, until the field is left
  let name = $derived(template.name);

  function saveName(): void {
    const typed = name.trim();
    if (typed && typed !== template.name) {
      void library.rename(template, typed);
    } else {
      name = template.name;
    }
  }

  async function copy(): Promise<void> {
    const id = await library.copy(template);
    if (id) {
      oncopy(id);
    }
  }
</script>

<li>
  <Band tone={toneOf(template.category)}>
    <div class="head">
      <NameInput
        bind:value={name}
        label={t("templates.templateName")}
        readonly={!canCreate}
        onblur={saveName}
        onkeydown={(event) => event.key === "Enter" && event.currentTarget.blur()}
      />
      <button type="button" class="close" aria-label={t("common.close")} onclick={onclose} {@attach (n) => n.focus()}>
        ×
      </button>
    </div>

    {#if signers}
      <InkLine steps={signerSteps(signers)} size="row" label="" />
    {/if}
    <p>{t("library.signers", { count: signers })}</p>

    <div class="choices">
      <div>
        <p class="caption">{t("templates.category")}</p>
        <Choice
          label={t("templates.category")}
          options={[{ value: "", label: t("library.noCategory") }, ...categoryOptions()]}
          disabled={!canCreate}
          bind:value={
            () => template.category?.toLowerCase() ?? "", (value) => void library.setCategory(template, value)
          }
        />
      </div>
      <div class="folder">
        <Field
          type="select"
          label={t("templates.folder")}
          options={folders}
          disabled={!canCreate}
          bind:value={() => folderOf(template, library.folders), (value) => void library.move(template, value)}
        />
      </div>
    </div>

    <div class="actions">
      {#if canCreate}
        <Button href="/documents/new?template={template.id}">{t("library.send")}</Button>
        <Button kind="small" href="/templates/{template.id}/edit">{t("library.editor")}</Button>
      {/if}
      <Button kind="small" href="/templates/{template.id}/view" target="_blank">{t("library.view")}</Button>
      {#if canCreate}
        <Button kind="small" busy={library.copying} onclick={copy}>{t("library.copy")}</Button>
        <span class="last">
          <Button
            kind="small"
            onclick={() => {
              library.remove(template);
              onclose();
            }}
          >
            {t("common.delete")}
          </Button>
        </span>
      {/if}
    </div>
  </Band>
</li>

<style>
  li {
    border-top: 1px solid var(--line);
  }
  li > :global(.band) {
    padding-block: 14px 20px;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
  }
  .close {
    flex: none;
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    font-size: 30px;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  p {
    margin: 0;
  }
  .choices {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 14px 26px;
    margin-top: 14px;
  }
  .caption {
    margin-bottom: 4px;
    font-weight: 600;
  }
  .folder {
    min-width: min(240px, 100%);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 8px;
    margin-top: 16px;
  }
  .last {
    margin-left: auto;
  }
</style>
