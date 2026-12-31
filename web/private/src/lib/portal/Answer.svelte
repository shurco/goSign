<!-- The input of one field, by its type. -->
<script lang="ts">
  import { isAnswer } from "@/editor/checks";
  import type { Field } from "@/editor/form";
  import { t } from "@/i18n/index.svelte";
  import { isSignature } from "./answers";
  import CellsAnswer from "./inputs/CellsAnswer.svelte";
  import ChoiceAnswer from "./inputs/ChoiceAnswer.svelte";
  import FileAnswer from "./inputs/FileAnswer.svelte";
  import TextAnswer from "./inputs/TextAnswer.svelte";
  import SignaturePad from "./SignaturePad.svelte";
  import type { PortalState } from "./state.svelte";

  interface Props {
    portal: PortalState;
    field: Field;
    label: string;
    onvalue: (value: unknown) => void;
  }

  let { portal, field, label, onvalue }: Props = $props();

  const value = $derived(portal.values[field.id]);
</script>

{#if ["checkbox", "radio", "select", "multiple"].includes(field.type)}
  <ChoiceAnswer {field} {label} {value} {onvalue} />
{:else if field.type === "cells"}
  <CellsAnswer {field} {label} {value} {onvalue} />
{:else if ["image", "file", "stamp"].includes(field.type)}
  <FileAnswer
    {field}
    {value}
    {onvalue}
    onfile={(file) => portal.uploads.send(field.id, file)}
    upload={portal.uploads.states[field.id]}
  />
{:else if field.type === "signature" || field.type === "initials"}
  <SignaturePad {field} signing={portal.signingOf(field)} {value} {onvalue} />
{:else}
  <TextAnswer {field} {label} {value} {onvalue} />
{/if}

{#if field.look.show_id && isSignature(field.type) && isAnswer(value)}
  <p>
    {t(field.type === "stamp" ? "portal.signature.stampId" : "portal.signature.id", {
      id: portal.submission.signatureId(field)
    })}
  </p>
{/if}
