<!--
  Invitations to one or several addresses with one role. Those that the server has refused stay in
  the field with the reason, the others are sent.
-->
<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Band, { type Tone } from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import { flush, toast } from "@/ui/toast.svelte";
  import { parseEmails } from "./people";
  import type { Role } from "./rights";

  interface Props {
    /** Roles that the reader may invite with */
    roles: readonly Role[];
    onsent: () => Promise<void>;
    onclose: () => void;
    tone?: Tone;
    /** Text of the link that calls onclose, "Cancel" without it */
    closeLabel?: string;
  }

  let { roles, onsent, onclose, tone = "yellow", closeLabel }: Props = $props();

  let emails = $state("");
  let role = $state<Role>(untrack(() => (roles.includes("member") ? "member" : roles[0])));
  let error = $state("");
  /** The addresses that were invited while others were refused */
  let done = $state("");
  let busy = $state(false);
  let form: HTMLFormElement;

  onMount(() => form.querySelector("textarea")?.focus());

  async function send(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    const list = parseEmails(emails);
    if (!list.length) {
      error = t("teams.emailRequired");
      return;
    }

    busy = true;
    error = "";
    done = "";
    // A removal that still waits would answer "already a member", or take the new invitation back
    await flush();
    const refused: { email: string; reason: string }[] = [];
    for (const email of list) {
      try {
        await apiPost("/members/invitations", { email, role });
      } catch (failure) {
        console.error("Failed to invite:", failure);
        refused.push({ email, reason: errorText(failure) });
      }
    }
    busy = false;

    const sent = list.filter((email) => !refused.some((other) => other.email === email));
    emails = refused.map(({ email }) => email).join(", ");
    error = refused.map(({ email, reason }) => `${email}: ${reason}`).join(" ");
    done = refused.length ? sent.join(", ") : "";
    if (sent.length) {
      toast(t("teams.invitationsSent", { count: sent.length }));
      await onsent();
    }
    if (!refused.length) {
      onclose();
    }
  }
</script>

<Band {tone}>
  <form bind:this={form} onsubmit={send} novalidate>
    <Field type="textarea" label={t("teams.emails")} bind:value={emails} hint={t("teams.emailsHint")} {error} />
    <Choice
      kind="tags"
      label={t("organizationMembers.role")}
      options={roles.map((value) => ({ value, label: t(`organizationMembers.${value}`) }))}
      bind:value={role}
    />
    <p>{t(`teams.roleHint.${role}`)}</p>
    {#if done}
      <p role="status">{t("access.sentTo", { emails: done })}</p>
    {/if}
    <div class="actions">
      <Button type="submit" {busy}>{t("teams.sendInvitation")}</Button>
      <Button kind="link" onclick={onclose}>{closeLabel ?? t("common.cancel")}</Button>
    </div>
  </form>
</Band>

<style>
  form {
    display: grid;
    gap: 10px;
    max-width: 620px;
    padding-block: 16px;
  }
  p {
    margin: 0;
    font-size: 14px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 20px;
  }
</style>
