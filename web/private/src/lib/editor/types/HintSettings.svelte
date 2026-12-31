<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Field from "@/ui/Field.svelte";
  import type { Field as FormField, Hint } from "../form";
  import type { Editor } from "../state.svelte";
  import { patch } from "./patch";

  let { editor, field }: { editor: Editor; field: FormField } = $props();

  const set = (change: Partial<Hint>, input: string) =>
    patch(editor, field, { hint: { ...field.hint, ...change } }, input);
</script>

<Field
  label={t("layout.hintTitle")}
  placeholder={t("layout.hintTitlePlaceholder")}
  onblur={editor.seal}
  bind:value={() => field.hint.title, (title) => set({ title }, "hintTitle")}
/>
<Field
  label={t("layout.hintText")}
  type="textarea"
  placeholder={t("layout.hintTextPlaceholder")}
  onblur={editor.seal}
  bind:value={() => field.hint.text, (text) => set({ text }, "hintText")}
/>
