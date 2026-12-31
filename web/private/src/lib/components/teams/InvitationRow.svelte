<!-- An invitation that waits: dots in place of loops, its end and what the reader may do with it. -->
<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { mailbox } from "./people";
  import { invitableRoles } from "./rights";
  import type { OrganizationInvitation } from "@/models";

  interface Props {
    invitation: OrganizationInvitation;
    /** Role of who reads the list, a manager */
    actor: string;
    onresend: () => Promise<void>;
    onrevoke: () => void;
  }

  let { invitation, actor, onresend, onrevoke }: Props = $props();

  let busy = $state(false);
  const email = $derived(invitation.email);

  async function resend(): Promise<void> {
    busy = true;
    await onresend();
    busy = false;
  }
</script>

<li class="person">
  <div class="line"><InkLine steps={[{ label: mailbox(email), state: "waiting" }]} size="row" label="" /></div>
  <div class="who"><b>{email}</b></div>
  <span class="role">{t(`organizationMembers.${invitation.role}`)}</span>
  <small class="since">{t("teams.until", { date: d(invitation.expires_at) })}</small>
  <div class="actions">
    <!-- An administrator cannot send the invitation of an administrator, only revoke it -->
    {#if (invitableRoles(actor) as string[]).includes(invitation.role)}
      <Button kind="small" {busy} aria-label={t("teams.resendTo", { email })} onclick={resend}>
        {t("teams.resend")}
      </Button>
    {/if}
    <Button kind="small" aria-label={t("teams.revokeFor", { email })} onclick={onrevoke}>{t("teams.revoke")}</Button>
  </div>
</li>
