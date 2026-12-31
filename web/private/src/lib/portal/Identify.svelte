<!-- The sender did not say who signs. -->
<script lang="ts">
  import { untrack } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import type { Snippet } from "svelte";
  import type { PortalState } from "./state.svelte";
  import Screen from "./Screen.svelte";

  let { portal, sender, menu }: { portal: PortalState; sender: string; menu: Snippet } = $props();

  // What the sender has given, once: the fields are the signer's after that
  const me = untrack(() => portal.data!.me);
  let name = $state(me.name ?? "");
  let email = $state(me.email ?? "");
  let errors = $state({ name: "", email: "", form: "" });
  let busy = $state(false);

  async function submit(event: Event): Promise<void> {
    event.preventDefault();
    errors = {
      name: name.trim() ? "" : t("portal.identify.needName"),
      email: /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim()) ? "" : t("portal.identify.needEmail"),
      form: ""
    };
    if (errors.name || errors.email || busy) {
      return;
    }
    busy = true;
    try {
      await portal.identify(name.trim(), email.trim());
    } catch (error) {
      errors.form = errorText(error);
    } finally {
      busy = false;
    }
  }
</script>

<Screen tone="red" {sender} {menu}>
  <h1>{t("portal.identify.title")}</h1>
  <p>{t("portal.identify.text")}</p>
  <form id="identify" onsubmit={submit} novalidate>
    <Field
      label={t("portal.identify.name")}
      autocomplete="name"
      maxlength={255}
      bind:value={name}
      error={errors.name}
      ink={!!me.name}
    />
    <Field
      label={t("portal.identify.email")}
      type="email"
      autocomplete="email"
      maxlength={254}
      bind:value={email}
      error={errors.email}
      ink={!!me.email}
    />
  </form>
  <p role="alert">{errors.form}</p>
  {#snippet footer()}
    <Button type="submit" form="identify" {busy}>{t("portal.next")}</Button>
  {/snippet}
</Screen>
