<!-- One signature of the file: who and when in sight, the certificate under "Technical details". -->
<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
  import { formatMoment } from "@/utils/time";
  import type { FileSignature } from "./report";

  let { signature }: { signature: FileSignature } = $props();

  const unconfirmedName = $derived(signature.integrity === "passed" && !signature.name_in_certificate);
  const showHolder = $derived(
    unconfirmedName || Boolean(signature.name && signature.signer && signature.name !== signature.signer)
  );
</script>

<li>
  <b>{signature.name || signature.signer || "—"}</b>
  {#if signature.integrity !== "passed"}
    <p class="warning">{t("verify.notChecked")}</p>
  {/if}
  <!-- The name of the organization reads as the name of who has signed, if nothing says it is not -->
  {#if signature.issued_here}
    <p>{t("verify.sealName")}</p>
  {/if}
  {#if unconfirmedName}
    <p class="warning">{t("verify.ownName")}</p>
  {/if}
  <dl>
    {#if signature.timestamp_at}
      <dt>{t("verify.trustedTime")}</dt>
      <dd>{formatMoment(signature.timestamp_at)}</dd>
    {:else if signature.signed_at}
      <dt>{t("verify.claimedTime")}</dt>
      <dd>{formatMoment(signature.signed_at)}</dd>
    {/if}
    {#if signature.level}
      <dt>{t("verify.level")}</dt>
      <dd>{signature.level === "timestamp" ? t("verify.timestamp") : signature.level}</dd>
    {/if}
  </dl>
  {#if signature.expired_at}
    <p class="warning">{t("verify.expired", { date: d(signature.expired_at, "long") })}</p>
  {/if}
  {#if signature.added_to_page}
    <p class="warning">{t("verify.addedToPage", { page: signature.added_to_page })}</p>
  {/if}

  <details>
    <summary>{t("verify.technical")}</summary>
    <dl>
      {#if showHolder}
        <dt>{t("verify.holder")}</dt>
        <dd>{signature.signer || "—"}</dd>
      {/if}
      {#if signature.organization}
        <dt>{t("verify.organization")}</dt>
        <dd>{signature.organization}</dd>
      {/if}
      {#if signature.country}
        <dt>{t("verify.country")}</dt>
        <dd>{signature.country}</dd>
      {/if}
      <dt>{t("verify.issuer")}</dt>
      <dd>{signature.issuer || "—"}</dd>
      {#if signature.serial_number}
        <dt>{t("verify.serialNumber")}</dt>
        <dd>{signature.serial_number}</dd>
      {/if}
    </dl>
  </details>
</li>

<style>
  li {
    padding: 12px 0;
    border-bottom: 2px solid var(--line);
  }
  b {
    font: 800 26px/1.05 var(--font-display);
    overflow-wrap: anywhere;
  }
  .warning {
    margin: 6px 0;
    padding: 8px 12px;
    border-radius: 12px;
    background: var(--yellow);
  }
  dl {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
    gap: 2px 12px;
    margin: 6px 0;
  }
  dt {
    color: var(--text-2);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  summary {
    min-height: 44px;
    font-weight: 600;
    line-height: 44px;
    cursor: pointer;
  }
</style>
