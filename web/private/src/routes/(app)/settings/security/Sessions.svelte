<!--
  Where the account is signed in: every session with its browser, address and last use. One can be
  closed, or all but the one of this browser.
-->
<script lang="ts">
  import Loaded from "@/components/settings/Loaded.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { Session } from "@/models";
  import { ApiError, apiDelete } from "@/services/api";
  import { loadAll, type ListPart } from "@/services/list";
  import Badge from "@/ui/Badge.svelte";
  import Button from "@/ui/Button.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";
  import { deviceName } from "@/utils/device";
  import { formatMoment } from "@/utils/time";

  let sessions = $state<Session[]>([]);
  let loaded: Loaded;
  let heading: HTMLHeadingElement;
  /** Id of the session that is being closed */
  let closing = $state("");
  let askingOthers = $state(false);

  async function load(): Promise<void> {
    sessions = (await loadAll<ListPart<Session>>("/users/me/sessions")).items;
  }

  /** Loads the list again: a change of the password or of 2FA has closed sessions */
  export async function reload(): Promise<void> {
    await loaded.reload();
  }

  const name = (session: Session) => deviceName(session.user_agent) || t("security.unknownDevice");

  function details(session: Session): string {
    const when = session.current ? t("security.now") : formatMoment(session.last_seen_at);
    return [session.city, session.ip && `IP ${session.ip}`, when].filter(Boolean).join(" · ");
  }

  async function close({ id }: Session): Promise<void> {
    if (closing) {
      return;
    }
    closing = id;
    try {
      await apiDelete(`/users/me/sessions/${id}`);
      toast(t("security.closed"));
    } catch (error) {
      // Not found: it has ended by itself, the list shows that
      if (!(error instanceof ApiError && error.status === 404)) {
        toastError(error);
        return;
      }
    } finally {
      closing = "";
    }
    await reload();
    heading.focus(); // the button that had the focus is gone with its row
  }

  async function closeOthers(): Promise<boolean> {
    try {
      await apiDelete("/users/me/sessions");
    } catch (error) {
      toastError(error);
      return false;
    }
    toast(t("security.othersClosed"));
    await reload();
    return true;
  }
</script>

<section>
  <h2 bind:this={heading} tabindex="-1">{t("security.sessions")}</h2>
  <Loaded bind:this={loaded} {load}>
    <ul>
      {#each sessions as session (session.id)}
        <li>
          <div class="who">
            <h3>{name(session)}</h3>
            <p>{details(session)}</p>
          </div>
          {#if session.current}
            <Badge tone="mint">{t("security.thisSession")}</Badge>
          {:else}
            <Button
              kind="small"
              busy={closing === session.id}
              aria-label={t("security.closeDevice", { device: name(session) })}
              onclick={() => close(session)}
            >
              {t("common.close")}
            </Button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if sessions.some((session) => !session.current)}
      <Button kind="small" onclick={() => (askingOthers = true)}>{t("security.closeOthers")}</Button>
    {/if}
  </Loaded>
</section>

<Dialog
  bind:open={askingOthers}
  title={t("security.closeOthersTitle")}
  confirm={t("security.closeOthers")}
  danger
  onconfirm={closeOthers}
>
  <p>{t("security.closeOthersText")}</p>
</Dialog>

<style>
  ul {
    margin: 0 0 14px;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 16px;
    padding-block: 12px;
    border-bottom: 1px solid var(--line);
  }
  .who {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  h3,
  p {
    margin: 0;
  }
  h3 {
    font-size: 22px;
  }
  p {
    color: var(--text-2);
    font-variant-numeric: tabular-nums;
  }
</style>
