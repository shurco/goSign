<!-- The name and description of an organization: of a new one, or changed in its place in the list. -->
<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { d, t } from "@/i18n/index.svelte";
  import { errorText } from "@/services/api-errors";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import type { UserOrganization } from "@/models";

  interface Props {
    /** Absent for a new one */
    organization?: UserOrganization;
    submit: string;
    /** A rejection keeps the form open and tells why */
    onsave: (values: { name: string; description: string }) => Promise<void>;
    oncancel: () => void;
  }

  let { organization, submit, onsave, oncancel }: Props = $props();

  // A list that is loaded again must not undo what is being typed
  let name = $state(untrack(() => organization?.name ?? ""));
  let description = $state(untrack(() => organization?.description ?? ""));
  let nameError = $state("");
  let error = $state("");
  let busy = $state(false);
  let form: HTMLFormElement;

  onMount(() => form.querySelector("input")?.focus());

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    error = "";
    nameError = name.trim() ? "" : t("teams.nameRequired");
    if (nameError) {
      return;
    }
    busy = true;
    try {
      await onsave({ name: name.trim(), description: description.trim() });
    } catch (failure) {
      console.error("Failed to save the organization:", failure);
      error = errorText(failure);
    } finally {
      busy = false;
    }
  }
</script>

<Band tone="yellow">
  <form bind:this={form} onsubmit={save} novalidate>
    <Field label={t("teams.name")} bind:value={name} maxlength={100} required error={nameError} />
    <Field type="textarea" label={t("teams.description")} bind:value={description} maxlength={500} />
    {#if organization}
      <p>{t("teams.createdOn", { date: d(organization.created_at) })}</p>
    {/if}
    <p class="error" role="alert">{error}</p>
    <div class="actions">
      <Button type="submit" {busy}>{submit}</Button>
      <Button kind="link" onclick={oncancel}>{t("common.cancel")}</Button>
    </div>
  </form>
</Band>

<style>
  form {
    display: grid;
    gap: 10px;
    max-width: 520px;
    padding-block: 16px;
  }
  p {
    margin: 0;
    font-size: 14px;
  }
  .error {
    font-weight: 600;
    color: var(--error);
  }
  .error:empty {
    margin-top: -10px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 20px;
  }
</style>
