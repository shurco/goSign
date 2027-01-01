<!-- The whole archive of the organization as one file. The email about a ready export leads here. -->
<script lang="ts">
  import ExportForm from "@/components/settings/ExportForm.svelte";
  import ExportRow from "@/components/settings/ExportRow.svelte";
  import {
    buildExport,
    downloadExport,
    isBuilding,
    isGone,
    refusedText,
    type Export
  } from "@/components/settings/exports";
  import Loaded from "@/components/settings/Loaded.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiDelete } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import { loadAll, type ListPart } from "@/services/list";
  import Dialog from "@/ui/Dialog.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";

  const POLL_MS = 3000;
  /** What an archive has, by the names of its files */
  const INSIDE = `index.csv
YEAR/MONTH/NAME_ID/
  signed.pdf | page-001.pdf …
  events.json
  fields.json
  attachments/
templates/NAME_ID/
SHA256SUMS
README.txt`;

  let loader = $state<Loaded>();
  let items = $state<Export[]>([]);
  /** The one that is asked about before it is deleted */
  let removing = $state<Export>();

  const building = $derived(items.some(isBuilding));

  async function load(): Promise<void> {
    items = (await loadAll<ListPart<Export>>("/exports")).items;
  }

  const reload = async (): Promise<void> => loader?.reload();

  // Asks how far the build is, one request after the other
  $effect(() => {
    if (!building) {
      return;
    }
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    const next = () => {
      timer = setTimeout(async () => {
        await reload();
        if (live) {
          next();
        }
      }, POLL_MS);
    };
    next();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  });

  async function download({ id }: Export): Promise<void> {
    try {
      if (await downloadExport(id)) {
        return;
      }
      toast(t("exports.gone"), { keep: true });
    } catch (error) {
      console.error("Failed to download an export:", error);
      toast(isGone(error) ? t("exports.gone") : errorText(error), { keep: true });
    }
    await reload();
  }

  async function rebuild(item: Export): Promise<void> {
    try {
      await buildExport(item);
    } catch (error) {
      console.error("Failed to start an export:", error);
      toast(refusedText(error), { keep: true });
    }
    await reload();
  }

  async function remove(): Promise<void> {
    try {
      await apiDelete(`/exports/${removing!.id}`);
    } catch (error) {
      if (!isGone(error)) {
        console.error("Failed to delete an export:", error);
        toastError(error);
      }
    }
    await reload();
  }
</script>

<section>
  <p>{t("exports.intro")}</p>
  <Loaded bind:this={loader} {load}>
    <ExportForm {building} onbuilt={reload} />
    <h2>{t("exports.list")}</h2>
    <ul>
      {#each items as item (item.id)}
        <ExportRow
          {item}
          ondownload={() => download(item)}
          onrebuild={() => rebuild(item)}
          ondelete={() => (removing = item)}
        />
      {:else}
        <li>{t("exports.none")}</li>
      {/each}
    </ul>
  </Loaded>
</section>

<section>
  <h2>{t("exports.insideTitle")}</h2>
  <pre translate="no">{INSIDE}</pre>
  <p>{t("exports.insideText")}</p>
  <p>{t("exports.check")}</p>
</section>

<Dialog
  bind:open={() => !!removing, (open) => !open && (removing = undefined)}
  title={t("exports.deleteTitle")}
  confirm={t("common.delete")}
  danger
  onconfirm={remove}
>
  <p>{t("exports.deleteText")}</p>
</Dialog>

<style>
  section {
    max-width: 720px;
  }
  p {
    margin: 0 0 14px;
  }
  h2 {
    margin-top: 28px;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  pre {
    margin: 0 0 14px;
    padding: 10px 12px;
    border: 1px solid var(--line);
    border-radius: 10px;
    font:
      500 13px/1.55 ui-monospace,
      Menlo,
      monospace;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
