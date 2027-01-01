<!--
  The question before a member is removed. What they have made stays, and the API keys of the
  organization keep working, so it names those that they may know.
-->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { OrganizationMember } from "@/models";
  import { loadAll, type ListPart } from "@/services/list";
  import Dialog from "@/ui/Dialog.svelte";
  import { memberName } from "./people";

  interface Key {
    id: string;
    name: string;
    /** The last four characters of the key, empty for an old one */
    hint: string;
    enabled: boolean;
    expires_at?: string;
  }

  interface Props {
    /** Whose removal is asked about, null while nothing is asked */
    member: OrganizationMember | null;
    onremove: (member: OrganizationMember) => void;
  }

  let { member = $bindable(), onremove }: Props = $props();

  const name = $derived(member ? memberName(member) : "");

  async function workingKeys(): Promise<Key[]> {
    const { items } = await loadAll<ListPart<Key>>("/settings/api");
    return items.filter((key) => key.enabled && !(key.expires_at && Date.parse(key.expires_at) < Date.now()));
  }

  /** Null while they are read */
  let keys = $state.raw<Key[] | "failed" | null>(null);

  // Asked anew for every question. An answer that comes after it is closed is dropped.
  $effect(() => {
    if (!member) {
      return;
    }
    let asked = true;
    keys = null;
    workingKeys().then(
      (found) => asked && (keys = found),
      (error) => {
        console.error("Failed to load the API keys:", error);
        if (asked) {
          keys = "failed";
        }
      }
    );
    return () => (asked = false);
  });
</script>

<Dialog
  bind:open={() => member !== null, (open) => open || (member = null)}
  title={t("access.removeTitle", { name })}
  confirm={t("teams.remove")}
  danger
  waiting={keys === null}
  onconfirm={() => onremove(member!)}
>
  <p>{t("access.documentsStay")}</p>
  {#if keys === null}
    <p role="status">{t("common.loading")}</p>
  {:else if keys === "failed"}
    <p role="alert">{t("access.keysUnknown")}</p>
  {:else if keys.length}
    <p>{t("access.keysStay", { name })}</p>
    <ul>
      {#each keys as key (key.id)}
        <li>
          {key.name}
          {#if key.hint}<code>fm_live_…{key.hint}</code>{/if}
        </li>
      {/each}
    </ul>
    <p><a href="/settings/api-keys">{t("prefs.sections.api-keys")}</a></p>
  {/if}
</Dialog>

<style>
  p,
  ul {
    margin: 8px 0 0;
  }
  ul {
    padding-left: 20px;
  }
</style>
