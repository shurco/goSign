<!-- A line of the history of a document. -->
<script lang="ts">
  import type { JournalEvent, SignerDetail } from "./detail";
  import { eventDetails, eventTitle } from "./event-text";

  interface Props {
    event: JournalEvent;
    signers: SignerDetail[];
    time: (value: string) => string;
  }

  let { event, signers, time }: Props = $props();
</script>

<li>
  <time datetime={event.at}>{time(event.at)}</time>
  <span>
    <b>{eventTitle(event, signers)}</b>
    {#each eventDetails(event) as line (line)}
      <small>{line}</small>
    {/each}
  </span>
</li>

<style>
  li {
    display: grid;
    grid-template-columns: 128px minmax(0, 1fr);
    gap: 2px 14px;
    padding: 9px 0;
    border-top: 1px solid var(--line);
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  b {
    display: block;
    font-weight: 600;
  }
  small {
    display: block;
    font-size: 13px;
    color: var(--text-2);
  }

  @media (max-width: 479.98px) {
    li {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
