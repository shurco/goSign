<script lang="ts">
  import { untrack } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import NameInput from "./NameInput.svelte";

  interface Props {
    initial?: string;
    /** False keeps the form open with what is typed */
    onsave: (name: string) => Promise<boolean>;
    onclose: () => void;
  }

  let { initial = "", onsave, onclose }: Props = $props();

  let name = $state(untrack(() => initial));
  let busy = $state(false);

  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy || !name.trim()) {
      return;
    }
    busy = true;
    if (await onsave(name.trim())) {
      onclose();
    }
    busy = false;
  }
</script>

<form onsubmit={submit}>
  <NameInput
    bind:value={name}
    label={t("templates.folderName")}
    placeholder={t("templates.folderName")}
    onkeydown={(event) => event.key === "Escape" && onclose()}
    {@attach (node: HTMLElement) => node.focus()}
  />
  <Button kind="small" type="submit" disabled={!name.trim()} {busy}>{t("common.save")}</Button>
  <Button kind="small" onclick={onclose}>{t("common.cancel")}</Button>
</form>

<style>
  form {
    --name-size: 30px;
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 8px;
    min-width: 0;
    padding-block: 8px;
  }
  form > :global(input) {
    flex-basis: 200px;
    border-bottom-color: var(--on-band);
  }
</style>
