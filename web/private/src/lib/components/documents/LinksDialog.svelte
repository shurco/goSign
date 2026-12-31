<!--
  The links of the signers: copy one, copy all, open. Whoever has a link can sign, and the journal
  keeps who asked for it, so a link is asked only on a press.
-->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Dialog from "@/ui/Dialog.svelte";

  interface LinkSigner {
    id: string;
    role_id: string;
    name: string;
    email: string;
  }

  interface Props {
    open: boolean;
    documentId: string;
    signers: LinkSigner[];
    /** Of the form, to tell signers without a name apart */
    roles?: { id: string; name: string }[];
  }

  let { open = $bindable(), documentId, signers, roles = [] }: Props = $props();

  let note = $state("");
  /** Text to copy by hand: a browser can refuse the clipboard after a request */
  let manual = $state("");

  $effect.pre(() => {
    if (open) {
      note = "";
      manual = "";
    }
  });

  const roleName = (signer: LinkSigner): string => roles.find((role) => role.id === signer.role_id)?.name ?? "";
  const label = (signer: LinkSigner): string =>
    signer.name.trim() || signer.email || roleName(signer) || t("history.signer");
  const about = (signer: LinkSigner): string =>
    [signer.email, roleName(signer)].filter((text) => text && text !== label(signer)).join(", ");

  const fetchLink = async (signer: LinkSigner): Promise<string> =>
    (await apiPost<{ link: string }>(`/documents/${documentId}/signers/${signer.id}/link`)).data.link;

  function failed(error: unknown): void {
    console.error("Failed to get a signing link:", error);
    note = errorText(error);
  }

  async function copy(text: () => Promise<string>): Promise<void> {
    note = "";
    manual = "";
    let value: string;
    try {
      value = await text();
    } catch (error) {
      failed(error);
      return;
    }
    try {
      await navigator.clipboard.writeText(value);
      note = t("docs.linksCopied");
    } catch {
      manual = value;
    }
  }

  const copyOne = (signer: LinkSigner) => copy(() => fetchLink(signer));

  const copyAll = () =>
    copy(async () => {
      const links = await Promise.all(signers.map(async (s) => `${label(s)}: ${await fetchLink(s)}`));
      return links.join("\n");
    });

  async function openLink(signer: LinkSigner): Promise<void> {
    // The tab is opened by the press itself, or the browser blocks it
    const tab = window.open("", "_blank");
    if (tab) {
      tab.opener = null;
    }
    try {
      const link = await fetchLink(signer);
      (tab ?? window).location.assign(link);
    } catch (error) {
      tab?.close();
      failed(error);
    }
  }
</script>

<!-- The action of the window leaves it open -->
<Dialog
  bind:open
  title={t("history.linksTitle")}
  confirm={t("history.copyAll")}
  cancel={t("history.close")}
  onconfirm={async () => {
    await copyAll();
    return false;
  }}
>
  <p>{t("history.linksWarning")}</p>
  <ul>
    {#each signers as signer (signer.id)}
      <li>
        <span>
          <b>{label(signer)}</b>
          <small>{about(signer)}</small>
        </span>
        <Button kind="small" onclick={() => copyOne(signer)}>{t("history.copy")}</Button>
        <Button kind="small" onclick={() => openLink(signer)}>{t("history.open")}</Button>
      </li>
    {/each}
  </ul>
  <p role="status">{note}</p>
  {#if manual}
    <label>
      {t("history.copyByHand")}
      <textarea readonly rows={Math.min(6, manual.split("\n").length + 1)} onfocus={(e) => e.currentTarget.select()}
        >{manual}</textarea
      >
    </label>
  {/if}
</Dialog>

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    padding: 10px 0;
    border-top: 1px solid var(--line);
  }
  span {
    flex: 1 1 160px;
    min-width: 0;
  }
  b {
    display: block;
    font-weight: 600;
  }
  small {
    font-size: 13px;
    color: var(--text-2);
  }
  textarea {
    display: block;
    box-sizing: border-box;
    width: 100%;
    margin-top: 4px;
    padding: 9px 11px;
    border: 2px solid var(--field-border);
    border-radius: 10px;
    font: inherit;
    color: var(--ink);
    background: var(--paper);
  }
</style>
