<!-- The last deliveries of a webhook as a line of ink: loops arrived, dots wait, a cut did not arrive. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import type { InkStep } from "@/ui/ink";
  import type { Delivery } from "./log";

  interface Props {
    /** The newest first, as the server lists them */
    deliveries: Delivery[];
    size: "row" | "band";
  }

  let { deliveries, size }: Props = $props();

  const INK = { delivered: "done", pending: "waiting", failed: "declined" } as const;

  // The line is written from the left: the newest is at its end
  const steps = $derived<InkStep[]>(
    deliveries.toReversed().map((delivery) => ({ label: delivery.event_id, state: INK[delivery.state] }))
  );
  const count = (state: Delivery["state"]): number => deliveries.filter((d) => d.state === state).length;
</script>

<div
  role="img"
  aria-label={t("webhookLog.lastDeliveries", {
    total: deliveries.length,
    waiting: count("pending"),
    failed: count("failed")
  })}
>
  <InkLine {steps} {size} names={false} label="" />
</div>
