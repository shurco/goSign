<!--
  A page that is not there, or that did not open. Who is signed in has the cabinet around it. A
  document of another organization gets the same words as a wrong address, so a stranger does not
  learn whether it exists.
-->
<script lang="ts">
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { getLocale, t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { signedIn } from "@/utils/auth";
  import Shell from "./Shell.svelte";

  let { status }: { status: number } = $props();

  const currentUser = useCurrentUser();
  const hasSession = signedIn();
  const notFound = $derived(status === 404);

  // When it happened, for the administrator to find it in the logs
  const moment = new Date();
  const time = $derived(
    new Intl.DateTimeFormat(getLocale(), {
      day: "numeric",
      month: "long",
      hour: "numeric",
      minute: "2-digit",
      timeZoneName: "short"
    }).format(moment)
  );

  const title = $derived(t(notFound ? "shell.error.notFound" : "shell.error.failed"));
  const text = $derived.by(() => {
    if (!notFound) {
      return t("shell.error.failedText", { time });
    }
    if (!hasSession) {
      return t("shell.error.brokenLink");
    }
    const organization = currentUser.organization?.name;
    const where = organization ? ` ${t("shell.error.youAreIn", { organization })}` : "";
    return `${t("shell.error.notFoundText")}${where}`;
  });
</script>

<svelte:head>
  <title>{title} · Firmisto</title>
</svelte:head>

{#snippet screen()}
  <div class="ui error">
    <div class="drawing">
      {#if notFound}
        <!-- 404, written by hand on the line, which goes on in dots -->
        <svg viewBox="130 35 660 215" role="img" aria-label="404">
          <path
            d="M-2000 230H850M262 52C236 108 198 154 144 194L330 186M306 108C298 150 292 190 288 230M490 230C448 228 424 188 430 142C437 86 468 50 508 52C552 54 578 96 570 148C562 200 532 232 490 230M702 52C676 108 638 154 584 194L770 186M746 108C738 150 732 190 728 230"
          />
          <path d="M880 230H3000" stroke-dasharray="1 36" />
        </svg>
      {:else}
        <!-- The pen runs dry in the middle of the line -->
        <InkLine
          steps={[
            { label: "Firmisto", state: "done" },
            { label: "", state: "waiting" }
          ]}
          size="hero"
          names={false}
          label=""
        />
      {/if}
    </div>
    <div class="words">
      <h1>{title}</h1>
      <div>
        <p>{text}</p>
        <div class="buttons">
          {#if !notFound}
            <Button onclick={() => window.location.reload()}>{t("shell.error.retry")}</Button>
            {#if hasSession}
              <Button kind="small" href="/documents">{t("shell.error.toDocuments")}</Button>
            {/if}
          {:else if hasSession}
            <Button href="/documents">{t("shell.error.toDocuments")}</Button>
            <Button kind="small" href="/organizations">{t("shell.error.switchOrganization")}</Button>
          {:else}
            <Button href="/auth/signin">{t("auth.signin")}</Button>
          {/if}
        </div>
      </div>
    </div>
  </div>
{/snippet}

{#if hasSession}
  <Shell>{@render screen()}</Shell>
{:else}
  <div class="ui visitor">
    <header class="brand"><a href="/">Firmisto</a></header>
    <main>{@render screen()}</main>
  </div>
{/if}

<style>
  .visitor {
    min-height: 100vh;
    min-height: 100dvh;
  }
  .brand {
    padding: 0 var(--gutter);
  }
  .brand a {
    font: 800 26px/62px var(--font-display);
    text-decoration: none;
  }
  .error {
    min-height: 100%;
    padding-top: 44px;
  }
  .drawing {
    overflow: hidden;
  }
  svg {
    display: block;
    width: 100%;
    height: clamp(130px, 22vw, 250px);
    overflow: visible;
    fill: none;
    stroke: currentColor;
    stroke-width: 15;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .words {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 20px 34px;
    padding: 34px var(--gutter) 40px;
  }
  h1 {
    flex: 1 1 320px;
    font-size: clamp(64px, 8vw, 76px);
  }
  .words > div {
    flex: 0 1 440px;
  }
  p {
    margin: 0 0 18px;
    font-size: 17px;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 10px;
  }

  @media (max-width: 767.98px) {
    .error {
      padding-top: 56px;
    }
    svg {
      stroke-width: 20;
    }
    .buttons {
      flex-direction: column;
      align-items: stretch;
    }
  }
</style>
