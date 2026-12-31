<!-- How the answer is printed -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Field from "@/ui/Field.svelte";
  import type { Field as FormField } from "../form";
  import type { Editor } from "../state.svelte";
  import { patchLook, toNumber } from "./patch";

  let { editor, field }: { editor: Editor; field: FormField } = $props();

  const options = (group: string, values: string[]) =>
    values.map((value) => ({ value, label: t(`layout.${group}.${value}`) }));

  function typeSize(text: string): void {
    const size = Math.round(toNumber(text) ?? 0);
    // Zero is the size that the server chooses
    if (size === 0 || (size >= 6 && size <= 72)) {
      patchLook(editor, field, { size }, "size");
    }
  }
</script>

<Field
  label={t("layout.fontSize")}
  type="number"
  min="6"
  max="72"
  placeholder="10"
  onblur={editor.seal}
  bind:value={() => String(field.look.size || ""), typeSize}
/>
<Field
  label={t("layout.color")}
  type="color"
  onblur={editor.seal}
  bind:value={() => field.look.color || "#000000", (color) => patchLook(editor, field, { color }, "color")}
/>
<Field
  label={t("layout.fontStyle.label")}
  type="select"
  options={options("fontStyle", ["regular", "bold", "italic", "bold_italic"])}
  bind:value={
    () => field.look.style || "regular",
    (style) => patchLook(editor, field, { style: style === "regular" ? "" : style })
  }
/>
<Field
  label={t("layout.align.label")}
  type="select"
  options={options("align", ["left", "center", "right"])}
  bind:value={() => field.look.align || "left", (align) => patchLook(editor, field, { align })}
/>
