<!-- Where the signing page may be shown in a frame, and what a site puts on its page for that. -->
<script lang="ts">
  import {
    addOrigin,
    addressProblem,
    loadOrigins,
    MAX_ORIGINS,
    removeOrigin,
    shownOrigins
  } from "@/components/settings/embed.svelte";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";

  const end = "</" + "script>"; // written whole, it would end the script of this file
  const code = `<div id="signing"></div>
<script src="${location.origin}/embed.js">${end}
<script>
  GoSign.open({
    url: "${location.origin}/embed/TOKEN",
    container: document.querySelector("#signing"),
    onEvent: (event) => console.log(event)
  });
${end}`;
  const EVENTS = "ready, resize, signed, completed, declined, expired, error";

  let entered = $state("");
  let busy = $state(false);
  /** Under the field */
  let wrong = $state("");
  /** Above the button: what is not about the address */
  let problem = $state("");

  const origins = $derived(shownOrigins());

  async function add(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    const address = entered.trim().replace(/\/+$/, "");
    wrong = !address
      ? t("embed.empty")
      : origins.length >= MAX_ORIGINS
        ? t("embed.tooMany", { count: MAX_ORIGINS })
        : "";
    problem = "";
    if (wrong) {
      return;
    }
    busy = true;
    try {
      await addOrigin(address);
      entered = "";
      toast(t("common.saved"));
    } catch (error) {
      if (error instanceof ApiError && error.data?.origin) {
        wrong = t(`embed.refused.${addressProblem(address)}`);
      } else {
        problem = errorText(error);
      }
    } finally {
      busy = false;
    }
  }

  async function copy(): Promise<void> {
    try {
      // There is no clipboard on a page without HTTPS
      await navigator.clipboard.writeText(code);
      toast(t("orgPrefs.copied"));
    } catch {
      toast(t("orgPrefs.copyFailed"), { keep: true });
    }
  }
</script>

<LeaveGuard dirty={!!entered.trim()} />

<section>
  <p>{t("embed.intro")}</p>
  <Loaded load={loadOrigins}>
    {#if origins.length}
      <ul aria-label={t("embed.listLabel")}>
        {#each origins as origin (origin)}
          <li>
            <b translate="no">{origin}</b>
            <Button
              kind="small"
              aria-label="{t('common.delete')}: {origin}"
              onclick={() => removeOrigin(origin, t("embed.removed"))}
            >
              {t("common.delete")}
            </Button>
          </li>
        {/each}
      </ul>
    {:else}
      <div class="card">
        <Band tone="yellow">
          <div class="inside">
            <h2>{t("embed.forbiddenTitle")}</h2>
            <p>{t("embed.forbiddenText")}</p>
          </div>
        </Band>
      </div>
    {/if}
    <form novalidate onsubmit={add}>
      <Field
        label={t("embed.field")}
        name="origin"
        type="url"
        autocomplete="off"
        spellcheck={false}
        placeholder="https://app.example.com"
        hint={t("embed.hint")}
        error={wrong}
        bind:value={entered}
      />
      {#if problem}
        <p class="problem" role="alert">{problem}</p>
      {/if}
      <div><Button type="submit" {busy}>{t("embed.add")}</Button></div>
    </form>
  </Loaded>
</section>

<section>
  <div class="card">
    <Band tone="ink">
      <div class="inside">
        <div class="head">
          <h2>{t("embed.codeTitle")}</h2>
          <Button kind="small" onclick={copy}>{t("orgPrefs.copy")}</Button>
        </div>
        <pre translate="no">{code}</pre>
        <p>{t("embed.token")}</p>
        <p>{t("embed.events", { events: EVENTS })}</p>
        <p><b>{t("embed.forged")}</b></p>
      </div>
    </Band>
  </div>
</section>

<style>
  section {
    max-width: 720px;
  }
  p {
    margin: 0 0 14px;
  }
  ul {
    margin: 0 0 14px;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    padding-block: 11px;
    border-bottom: 1px solid var(--line);
  }
  li b {
    flex: 1 1 220px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .card {
    overflow: hidden;
    margin-bottom: 14px;
    border-radius: 16px;
  }
  .inside {
    display: grid;
    gap: 10px;
    grid-template-columns: minmax(0, 1fr);
    padding-block: 16px 18px;
  }
  .inside :is(h2, p) {
    margin: 0;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }
  pre {
    margin: 0;
    padding: 10px 12px;
    border-radius: 10px;
    font:
      500 13px/1.55 ui-monospace,
      Menlo,
      monospace;
    color: var(--ink);
    background: var(--paper);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  form {
    display: grid;
    gap: 14px;
  }
  .problem {
    margin: 0;
    font-weight: 600;
    color: var(--error);
  }
</style>
