<!-- The band at the top of the screen: the folder that is open, or the favorite to send -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { Template, TemplateFolder } from "@/models";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { templateDrop } from "./drag";
  import { signerSteps } from "./view";

  interface Props {
    folder?: TemplateFolder;
    /** How many templates the folder has */
    count: number;
    featured?: Template;
    canCreate: boolean;
    onopen: (template: Template) => void;
    /** A template was dragged out of the folder */
    ondroptemplate: (id: string) => void;
  }

  let { folder, count, featured, canCreate, onopen, ondroptemplate }: Props = $props();
</script>

{#if folder}
  <div {@attach canCreate && templateDrop(ondroptemplate)}>
    <Band tone="ink">
      <div class="folder">
        <a class="back" href="/templates"><span aria-hidden="true">← </span>{t("library.allTemplates")}</a>
        <h1>{folder.name}</h1>
        <p>{t("library.templates", { count })}</p>
      </div>
    </Band>
  </div>
{:else if featured}
  <Band tone="lilac">
    <div class="featured">
      <div class="about">
        <h1><button type="button" onclick={() => onopen(featured)}>{featured.name}</button></h1>
        {#if featured.submitter_count}
          <InkLine steps={signerSteps(featured.submitter_count)} size="band" names={false} label="" />
        {/if}
        <p>
          {t("library.signers", { count: featured.submitter_count ?? 0 })}
          {#if featured.usage_count}
            · {t("library.sent", { count: featured.usage_count })}
          {/if}
        </p>
      </div>
      {#if canCreate}
        <div class="send">
          <Button href="/submissions?template={featured.id}">{t("library.send")}</Button>
        </div>
      {/if}
    </div>
  </Band>
{:else}
  <h1 class="unseen">{t("templates.title")}</h1>
{/if}

<style>
  .folder,
  .featured {
    padding-block: 8px 16px;
  }
  .back {
    display: inline-block;
    padding-block: 8px;
    font: 600 21px/1.1 var(--font-display);
    text-decoration: none;
  }
  .folder h1 {
    font-size: clamp(56px, 7vw, 88px);
  }
  p {
    margin: 8px 0 0;
  }
  .featured {
    display: flex;
    align-items: center;
    gap: 20px;
  }
  .about {
    flex: 1;
    min-width: 0;
  }
  .featured h1 {
    margin-bottom: 16px;
    font-size: clamp(56px, 8vw, 104px);
  }
  h1 button {
    padding: 0;
    border: 0;
    font: inherit;
    letter-spacing: inherit;
    text-align: left;
    overflow-wrap: anywhere;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  .send {
    flex: none;
  }
  .send :global(.button) {
    width: 150px;
    height: 150px;
    padding: 8px;
    border-radius: 50%;
    font-size: 36px;
    overflow-wrap: anywhere;
  }
  .unseen {
    position: absolute;
    overflow: hidden;
    width: 1px;
    height: 1px;
    clip-path: inset(50%);
    white-space: nowrap;
  }

  @media (max-width: 767.98px) {
    /* The top bar of a phone has the way back */
    .folder .back {
      display: none;
    }
    .featured {
      flex-direction: column;
      align-items: stretch;
    }
    .send :global(.button) {
      width: 100%;
      height: auto;
      border-radius: 25px;
      font-size: 25px;
    }
  }
</style>
