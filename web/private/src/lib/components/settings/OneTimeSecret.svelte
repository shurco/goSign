<!--
  A secret that the server tells only once: a new API key, the secret of a new webhook. It stays
  until the person says that it is saved. The page guards against leaving with LeaveGuard.
-->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import { toast } from "@/ui/toast.svelte";

  interface Props {
    title: string;
    text: string;
    value: string;
    /** Text of the button that puts the secret away */
    done: string;
    ondone: () => void;
  }

  let { title, text, value, done, ondone }: Props = $props();

  async function copy(): Promise<void> {
    try {
      // There is no clipboard on a page without HTTPS
      await navigator.clipboard.writeText(value);
      toast(t("orgPrefs.copied"));
    } catch {
      toast(t("orgPrefs.copyFailed"), { keep: true });
    }
  }
</script>

<div class="secret" role="status">
  <Band tone="yellow">
    <div class="inside">
      <h2>{title}</h2>
      <p>{text}</p>
      <code>{value}</code>
      <div class="actions">
        <Button onclick={copy}>{t("orgPrefs.copy")}</Button>
        <Button kind="small" onclick={ondone}>{done}</Button>
      </div>
    </div>
  </Band>
</div>

<style>
  .secret {
    overflow: hidden;
    margin-bottom: 18px;
    border-radius: 12px;
  }
  .inside {
    padding-block: 14px 16px;
  }
  p {
    margin: 0;
  }
  code {
    display: block;
    margin-block: 10px;
    padding: 10px 12px;
    border-radius: 8px;
    font:
      500 14px/1.4 ui-monospace,
      Menlo,
      monospace;
    color: var(--ink);
    background: var(--paper);
    overflow-wrap: anywhere;
    user-select: all;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
</style>
