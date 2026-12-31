<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
  import type { FileReport, FileStatus } from "./types";

  let { report }: { report: FileReport } = $props();

  const colors: Record<FileStatus, string> = {
    valid: "border-green-500 bg-green-50",
    unconfirmed: "border-yellow-500 bg-yellow-50",
    unverified: "border-yellow-500 bg-yellow-50",
    untrusted: "border-yellow-500 bg-yellow-50",
    unsigned: "border-gray-400 bg-gray-50",
    modified: "border-red-500 bg-red-50",
    revoked: "border-red-500 bg-red-50"
  };

  // Only if every signature that no authority vouches for is from this server.
  const ownSeal = $derived(
    report.status === "untrusted" &&
      report.signatures.some((s) => s.issued_here) &&
      report.signatures.every((s) => s.trust === "passed" || s.issued_here)
  );
  // The authority of these is known, so "no trusted authority knows who signed" would be wrong.
  const expired = $derived(
    report.status === "untrusted" &&
      report.signatures.some((s) => s.expired_at) &&
      report.signatures.every((s) => s.trust === "passed" || s.expired_at)
  );
  const title = $derived(expired ? "expired" : report.status);
  const addedLater = $derived(report.signatures.some((s) => s.added_to_page));
  const color = $derived(colors[report.status === "valid" && addedLater ? "unconfirmed" : report.status]);
  // The check knows the bytes. That all programs draw the same from them is only sure for our own files.
  const mayDiffer = $derived(!report.document && !["unsigned", "modified", "unverified"].includes(report.status));
</script>

<div role="status" class="rounded border-s-4 p-4 {color}">
  <strong class="block font-medium">{t(`verify.status.${title}`)}</strong>
  <p class="mt-2 text-sm">{ownSeal && !expired ? t("verify.issuedHere") : t(`verify.status.${title}Hint`)}</p>
  {#if addedLater}
    <p class="mt-2 text-sm font-medium text-yellow-900">{t("verify.addedLater")}</p>
  {/if}
  {#if mayDiffer}
    <p class="mt-2 text-sm text-gray-600">{t("verify.otherPrograms")}</p>
  {/if}

  <ul class="divide-y divide-gray-300">
    {#each report.signatures as signature, index (index)}
      {@const unconfirmedName = signature.integrity === "passed" && !signature.name_in_certificate}
      <li class="mt-3 pt-3 text-sm">
        {#if signature.integrity !== "passed"}
          <p class="mb-2 rounded bg-yellow-100 p-2 text-yellow-900">{t("verify.notChecked")}</p>
        {/if}
        <div class="font-medium break-words">{signature.name || signature.signer || "—"}</div>
        {#if unconfirmedName}
          <p class="text-yellow-900">{t("verify.ownName")}</p>
        {/if}
        <dl>
          {#if unconfirmedName || (signature.name && signature.signer && signature.name !== signature.signer)}
            <dt class="text-gray-500">{t("verify.holder")}</dt>
            <dd class="break-words">{signature.signer || "—"}</dd>
          {/if}
          {#if signature.organization}
            <dt class="text-gray-500">{t("verify.organization")}</dt>
            <dd class="break-words">{signature.organization}</dd>
          {/if}
          {#if signature.country}
            <dt class="text-gray-500">{t("verify.country")}</dt>
            <dd class="break-words">{signature.country}</dd>
          {/if}
          <dt class="text-gray-500">{t("verify.issuer")}</dt>
          <dd class="break-words">{signature.issuer || "—"}</dd>
          {#if signature.serial_number}
            <dt class="text-gray-500">{t("verify.serialNumber")}</dt>
            <dd class="break-all">{signature.serial_number}</dd>
          {/if}
          {#if signature.timestamp_at}
            <dt class="text-gray-500">{t("verify.trustedTime")}</dt>
            <dd>{d(signature.timestamp_at, "long")}</dd>
          {:else if signature.signed_at}
            <dt class="text-gray-500">{t("verify.claimedTime")}</dt>
            <dd>{d(signature.signed_at, "long")}</dd>
          {/if}
          {#if signature.level}
            <dt class="text-gray-500">{t("verify.level")}</dt>
            <dd>{signature.level === "timestamp" ? t("verify.timestamp") : signature.level}</dd>
          {/if}
        </dl>
        {#if signature.expired_at}
          <p class="mt-2 rounded bg-yellow-100 p-2 text-yellow-900">
            {t("verify.expired", { date: d(signature.expired_at, "long") })}
          </p>
        {/if}
        {#if signature.added_to_page}
          <p class="mt-2 rounded bg-yellow-100 p-2 text-yellow-900">
            {t("verify.addedToPage", { page: signature.added_to_page })}
          </p>
        {/if}
      </li>
    {/each}
  </ul>
</div>
