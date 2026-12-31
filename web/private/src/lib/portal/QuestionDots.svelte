<!-- A mark for every question: filled once it is answered, ringed where the signer stands. -->
<script lang="ts">
  import { isAnswer } from "@/editor/checks";
  import { t } from "@/i18n/index.svelte";
  import type { PortalState } from "./state.svelte";

  let { portal, current }: { portal: PortalState; current: string } = $props();

  const dots = $derived(
    portal.questions.map((step, i) => {
      const answered = isAnswer(portal.values[step.key]);
      const key = answered ? "portal.dots.answered" : "portal.dots.question";
      return { id: step.key, answered, label: t(key, { n: i + 1 }) };
    })
  );
</script>

<nav aria-label={t("portal.dots.region")}>
  {#each dots as dot (dot.id)}
    <button
      type="button"
      class={{ answered: dot.answered }}
      aria-label={dot.label}
      aria-current={dot.id === current ? "step" : undefined}
      onclick={() => portal.openQuestion(dot.id)}
    ></button>
  {/each}
</nav>

<style>
  nav {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
  }
  button {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    padding: 0;
    border: 0;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  button::before {
    content: "";
    box-sizing: border-box;
    width: 14px;
    height: 14px;
    border: 2px solid currentColor;
    border-radius: 50%;
  }
  .answered::before {
    background: currentColor;
  }
  [aria-current]::before {
    outline: 3px solid currentColor;
    outline-offset: 3px;
  }
</style>
