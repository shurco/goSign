<!-- The signers in their order, each with their fields in the order of questions -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { displayName } from "./naming";
  import RoleDot from "./RoleDot.svelte";
  import type { Editor } from "./state.svelte";
  import { TYPE_ICONS } from "./types/icons";

  let { editor }: { editor: Editor } = $props();

  const form = $derived(editor.form);
</script>

<aside>
  <h2>{t("layout.whoFillsWhat")}</h2>
  {#each form.roles as role, index (role.id)}
    <h3><RoleDot {form} roleId={role.id} /> {index + 1}. {role.name}</h3>
    <ul>
      {#each form.fields.filter((field) => field.role_id === role.id) as field (field.id)}
        <li>
          <button type="button" onclick={() => editor.show({ fieldId: field.id })}>
            <Icon name={TYPE_ICONS[field.type]} size={18} />
            <span>{displayName(field, form)}</span>
            {#if !field.required}<small>{t("layout.mark.optional")}</small>{/if}
          </button>
        </li>
      {/each}
    </ul>
  {/each}
</aside>

<style>
  aside {
    flex: none;
    width: clamp(288px, 23vw, 336px);
    overflow-y: auto;
    padding: 12px 10px;
    box-sizing: border-box;
  }
  h2 {
    font-size: 30px;
  }
  h3 {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 14px;
    font-size: 22px;
  }
  ul {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin: 6px 0 0;
    padding: 0;
    list-style: none;
  }
  button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    min-height: 40px;
    padding: 4px 10px;
    border: 0;
    border-radius: 10px;
    font: 600 14px var(--font-text);
    text-align: left;
    color: var(--ink);
    background: var(--paper);
    cursor: pointer;
  }
  span {
    flex: 1;
    overflow-wrap: anywhere;
  }
  small {
    color: var(--ink-2);
  }
  @media (max-width: 767.98px) {
    aside {
      width: 100%;
      max-height: 40%;
    }
    button {
      min-height: 44px;
    }
  }
</style>
