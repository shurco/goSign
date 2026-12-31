<!-- Several selected fields: whose they are, whether required, lining up, copy and removal -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import FieldInput from "@/ui/Field.svelte";
  import { duplicate, requestRemoval } from "./actions";
  import { updateFields } from "./commands/fields";
  import { alignFields, equalizeFields, type Edge } from "./commands/group";
  import type { Screen } from "./screen.svelte";
  import SettingsPanel from "./SettingsPanel.svelte";
  import type { Editor } from "./state.svelte";
  import Toggle from "./types/Toggle.svelte";

  let { editor, screen }: { editor: Editor; screen: Screen } = $props();

  const EDGES: Edge[] = ["left", "right", "top", "bottom"];

  const ids = $derived(editor.selection);
  const fields = $derived(editor.form.fields.filter((field) => ids.includes(field.id)));
  const role = $derived(fields.every((field) => field.role_id === fields[0]?.role_id) ? fields[0]?.role_id : "");
</script>

<SettingsPanel title={t("layout.selected", { count: ids.length })} onclose={() => (screen.settings = null)}>
  <FieldInput
    label={t("layout.whoFills")}
    type="select"
    options={[
      ...(role ? [] : [{ value: "", label: "—" }]),
      ...editor.form.roles.map((item) => ({ value: item.id, label: item.name }))
    ]}
    bind:value={() => role ?? "", (id) => id && editor.run(updateFields(ids, { role_id: id }))}
  />
  <Toggle
    label={t("layout.requiredAll")}
    checked={fields.every((field) => field.required)}
    onchange={(required) => editor.run(updateFields(ids, { required }))}
  />
  <fieldset>
    <legend>{t("layout.align.group")}</legend>
    {#each EDGES as edge (edge)}
      <Button kind="small" onclick={() => editor.run(alignFields(ids, edge))}>{t(`layout.align.${edge}`)}</Button>
    {/each}
  </fieldset>
  <fieldset>
    <legend>{t("layout.sameSize")}</legend>
    <Button kind="small" onclick={() => editor.run(equalizeFields(ids, "w"))}>{t("layout.width")}</Button>
    <Button kind="small" onclick={() => editor.run(equalizeFields(ids, "h"))}>{t("layout.height")}</Button>
  </fieldset>
  <fieldset>
    <Button kind="small" onclick={() => duplicate(editor, ids)}>{t("layout.duplicate")}</Button>
    <Button kind="small" onclick={() => requestRemoval(editor, screen, ids)}>{t("common.delete")}</Button>
  </fieldset>
</SettingsPanel>

<style>
  fieldset {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 6px;
    margin: 0;
    padding: 0;
    border: 0;
  }
</style>
