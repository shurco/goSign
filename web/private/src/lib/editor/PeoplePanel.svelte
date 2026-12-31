<!-- The signers: the chosen one is a row in their colour, the others are buttons -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { removeRoleWithNotice } from "./actions";
  import { addRole, moveRole, nextRole, renameRole, ROLE_LIMIT } from "./commands/people";
  import RoleDot from "./RoleDot.svelte";
  import { roleNumber, roleTone } from "./roles";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";

  let { editor, screen }: { editor: Editor; screen: Screen } = $props();

  const roles = $derived(editor.form.roles);

  function add(): void {
    const role = nextRole(editor.form);
    if (editor.run(addRole(role))) {
      editor.roleId = role.id;
      editor.select([]);
    }
  }

  function choose(id: string): void {
    editor.roleId = id;
    editor.select([]);
  }
</script>

<div class="people" role="group" aria-label={t("layout.signers")}>
  {#each roles as role, index (role.id)}
    {#if role.id === editor.roleId}
      <div class="chosen" data-tone={roleTone(editor.form, role.id)}>
        <span class="number">{roleNumber(editor.form, role.id)}</span>
        <input
          aria-label={t("layout.signerName")}
          value={role.name}
          maxlength="100"
          oninput={(event) =>
            editor.run(renameRole(role.id, event.currentTarget.value), { merge: { key: `role:${role.id}` } })}
          onblur={() => editor.seal()}
        />
        {#if roles.length > 1}
          <button
            type="button"
            aria-label={t("layout.signerUp", { name: role.name })}
            disabled={index === 0}
            onclick={() => editor.run(moveRole(role.id, -1))}
          >
            <Icon name="chevron-up" size={18} />
          </button>
          <button
            type="button"
            aria-label={t("layout.signerDown", { name: role.name })}
            disabled={index === roles.length - 1}
            onclick={() => editor.run(moveRole(role.id, 1))}
          >
            <Icon name="chevron-down" size={18} />
          </button>
          <button
            type="button"
            aria-label={t("layout.removeSigner", { name: role.name })}
            onclick={() => removeRoleWithNotice(editor, screen, role.id)}
          >
            <Icon name="x" size={18} />
          </button>
        {/if}
      </div>
    {:else}
      <button type="button" class="other" onclick={() => choose(role.id)}>
        <RoleDot form={editor.form} roleId={role.id} />
        {role.name}
      </button>
    {/if}
  {/each}
  {#if roles.length < ROLE_LIMIT}
    <button type="button" class="other more" onclick={add}>{t("layout.addSigner")}</button>
  {/if}
</div>

<style>
  .people {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    padding: 10px;
  }
  .chosen {
    display: flex;
    align-items: center;
    gap: 2px;
    width: 100%;
    padding: 2px 4px 2px 12px;
    border-radius: 10px;
    color: var(--text);
    background: var(--band);
  }
  .number:empty {
    display: none;
  }
  input {
    flex: 1;
    min-width: 0;
    border: 2px solid transparent;
    border-radius: 6px;
    font: 800 24px/1.3 var(--font-display);
    color: inherit;
    background: transparent;
  }
  input:focus,
  input:hover {
    border-color: var(--on-band);
  }
  .chosen button {
    display: grid;
    place-items: center;
    width: 32px;
    height: 36px;
    border: 0;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  .chosen button:disabled {
    opacity: 0.4;
  }
  .other {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 36px;
    max-width: 100%;
    padding: 0 10px;
    border: 2px solid transparent;
    border-radius: 10px;
    font: 800 18px var(--font-display);
    color: var(--ink);
    background: var(--paper);
    overflow-wrap: anywhere;
    cursor: pointer;
  }
  .more {
    border: 2px dashed var(--ink-2);
    background: transparent;
  }
  @media (pointer: coarse) {
    .chosen button,
    .other {
      min-width: 44px;
      min-height: 44px;
    }
  }
</style>
