<!-- Signature, initials and stamp -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { SIGN_METHODS, type Field, type SignMethod } from "../form";
  import type { Editor } from "../state.svelte";
  import { patchLook } from "./patch";
  import Toggle from "./Toggle.svelte";

  let { editor, field }: { editor: Editor; field: Field } = $props();

  const allowed = (method: SignMethod) => field.look.methods.includes(method);

  function allow(method: SignMethod, on: boolean): void {
    const methods = SIGN_METHODS.filter((item) => (item === method ? on : field.look.methods.includes(item)));
    patchLook(editor, field, { methods });
  }
</script>

{#if field.type === "stamp"}
  <Toggle
    label={t("layout.withLogo")}
    checked={field.look.with_logo}
    onchange={(with_logo) => patchLook(editor, field, { with_logo })}
  />
  <p>{t("layout.stampUpload")}</p>
{:else}
  <fieldset>
    <legend>{t("layout.methods.label")}</legend>
    {#each SIGN_METHODS as method (method)}
      <Toggle
        label={t(`layout.methods.${method}`)}
        checked={allowed(method)}
        disabled={allowed(method) && field.look.methods.length < 2}
        onchange={(checked) => allow(method, checked)}
      />
    {/each}
  </fieldset>
{/if}
<Toggle
  label={t(field.type === "stamp" ? "layout.showStampId" : "layout.showSignatureId")}
  checked={field.look.show_id}
  onchange={(show_id) => patchLook(editor, field, { show_id })}
/>

<style>
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
  }
  p {
    margin: 0;
    color: var(--ink-2);
  }
</style>
