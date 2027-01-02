# Text tags

Write a tag in a document where a field should stand, save the document as PDF and upload it. Firmisto makes the field and takes the tag out of the page.

```
{{signature signer=Client}}
{{text name="Tax id" signer=2 width=160 optional}}
{{date}}
```

A tag is `{{`, the type of the field, the parameters, `}}`. Upper and lower case do not matter in types and parameter names, and neither do spaces around them. Put a value with spaces in quotes. The curly and angle quotes that editors put in place of the typed ones work too.

The whole tag has to stand on one line and is at most 500 characters long.

## Types

`text`, `number`, `signature`, `initials`, `date`, `image`, `file`, `checkbox`, `radio`, `select`, `multiple`, `stamp`, `phone`.

A tag cannot make a field with cells. Add it in the editor.

## Parameters

| Parameter | Meaning |
|---|---|
| `name` | The name of the field, at most 100 characters. It is also its `external_name`, so `values` can fill it |
| `signer` | A name of a signer or their number from 1. Without it the field is for the first signer |
| `width`, `height` | The size in points (1/72 inch) |
| `optional` | The signer may leave the field empty. Every other field from a tag is required |
| `options` | The choices of `select` and `multiple`, and the one choice of `radio`, separated by `;` |
| `format` | Of a date, such as `DD.MM.YYYY` or `MMMM D, YYYY`. Of a number: `comma`, `dot`, `space`, `usd`, `eur`, `gbp` or `percent` |

## Size and place

The field starts where the tag starts. It is as wide as the tag and as high as its line, and it stands on that line. A signature is at least 120 × 40 points and grows upwards, so leave room above it. A checkbox or a radio button is a square of the height of the line. `width` and `height` replace all of this.

To make a field wider than its tag, use `width`. A smaller font makes a long tag take less room.

## One field in several places

Tags with the same `name`, type and signer are one field with several places. Initials on every page are `{{initials name=initials}}` on every page. A radio group is one tag for each choice:

```
{{radio name=Size options=Small}}   {{radio name=Size options=Large}}
```

Tags without a name are separate fields.

## Signers

In a template, a new name in `signer` adds a signer with that name, in the order in which the tags stand. A number is the place of a signer in the list, and signers up to that number are added. A template has at most 10 signers. Use names or numbers in one document, not both.

In a document made with `POST /v1/documents`, the signers are those of the request. `signer` is the `role_id` of one of them, or their number in the list; a `role_id` that is a number means that signer. A request without signers cannot take tags; send `"import": {"tags": false}` with it.

## When a tag is wrong

A tag that Firmisto cannot read stays in the text. The upload screens and `/v1/templates/{id}/pages`, `/v1/templates/{id}/from-file` and `/v1/templates/from-file` import the rest and answer with `import.problems`. `POST /v1/documents` and `POST /v1/templates` refuse the request with 422 `tags_invalid` and store nothing. The problems are in `data.problems`.

Each problem has `code`, `page` (from 1, over all files of the request), `page_id` if the page was stored, `text` with the tag, and its place as `x`, `y`, `w`, `h` in parts 0..1 of the page. One answer lists at most 100.

| Code | Reason |
|---|---|
| `broken_tag` | `{{` without `}}` on the same line, often because the line wrapped |
| `unknown_type` | The first word is not a type |
| `unknown_parameter` | A parameter that does not exist, or that the type does not take |
| `invalid_value` | A wrong value, an open quote, a parameter twice, or `radio` with two choices |
| `missing_options` | `radio`, `select` or `multiple` without `options` |
| `unknown_signer` | The document has no such signer |
| `too_many_signers` | More than 10 signers |
| `too_many_fields` | More than 500 fields, or more than 10,000 places or choices in the fields of one request |
| `outside_page` | The tag is outside the visible page |
| `tilted_tag` | The tag is in slanted or upright text |
| `too_much_text` | A page with braces and more than 100,000 characters. Its tags are not read |

Any `{{` in a document counts. If your files have double braces that are not tags, send `"import": {"tags": false}`. The same object turns off the fields of PDF forms with `"form": false`.

## Covered tags

Firmisto removes a tag from the file when the editor wrote it as a separate piece of text. Put it in a paragraph or a table cell of its own to get that. A tag that shares a piece of text with other words is painted over with white, and the answer has the warning `tags_covered`. The same happens when removing the text would change how the rest of the page looks.

Removing a tag means writing its page anew. Firmisto paints over instead on a page larger than about 2,000 × 2,000 points, on the pages of a long document that it reaches after 20 seconds, and once the tagged pages of a file have more than 200,000 objects and characters of tags together.

Firmisto cannot rewrite the text of a PDF made by the PDF library of macOS (Quartz, used for example by Print, then Save as PDF) without damaging the page. All tags of such a file are covered.

A covered tag does not show on the page, but its text can still be selected and read from the PDF, also after signing. Do not put anything private in a tag.

## Limits of what was checked

Tags were checked in PDF files of LibreOffice Writer, of Chrome, which writes PDF with the library that Google Docs uses, and of the PDF library of macOS. They were not checked in files of Microsoft Word, Pages or Google Docs themselves. Public files made by Word and Google Docs, without tags, kept the look of their pages.

Tags with letters spaced apart were read in these files. Normal spacing is still the safer choice.
