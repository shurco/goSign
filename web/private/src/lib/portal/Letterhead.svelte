<!-- Who sends, at the top of a screen: the logo and the name of the organization. -->
<script lang="ts" module>
  import { getContext, setContext } from "svelte";

  interface Mark {
    name?: string;
    /** A data URL, "" without a logo */
    logo: string;
  }

  const KEY = Symbol("letterhead");

  /** The page says once what every header below it shows */
  export function setLetterhead(read: () => Mark): void {
    setContext(KEY, read);
  }
</script>

<script lang="ts">
  /** Stands in until the document is here */
  let { sender }: { sender: string } = $props();

  const read = getContext<(() => Mark) | undefined>(KEY);
  const mark = $derived(read?.());
</script>

<span class="letterhead">
  {#if mark?.logo}
    <img src={mark.logo} alt="" />
  {/if}
  <span>{mark?.name || sender}</span>
</span>

<style>
  .letterhead {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 10px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  /* A logo is made for paper: on a colour it keeps its own */
  img {
    flex: none;
    max-width: 120px;
    max-height: 32px;
    padding: 4px;
    border-radius: 8px;
    object-fit: contain;
    background: var(--paper);
  }
</style>
