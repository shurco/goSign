<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";

  interface Props {
    /** Must not reject: the page tells about a failure itself */
    onresend: () => Promise<void>;
  }

  let { onresend }: Props = $props();

  /** The server sends one email a minute at most */
  const WAIT_SECONDS = 60;

  let left = $state(WAIT_SECONDS);
  let busy = $state(false);

  $effect(() => {
    const timer = setInterval(() => (left = Math.max(0, left - 1)), 1000);
    return () => clearInterval(timer);
  });

  async function resend(): Promise<void> {
    busy = true;
    await onresend();
    busy = false;
    left = WAIT_SECONDS;
  }
</script>

<Button kind="small" disabled={left > 0} {busy} onclick={resend}>
  {left > 0 ? t("account.resendIn", { seconds: left }) : t("account.resend")}
</Button>
