// Commands over the pages of a form.
import type { Field, Form, Page } from "../form";
import { removeFields, type Command } from "./fields";

/**
 * Pages of a file with the fields of its PDF form, which go to the first signer. No limit of fields is
 * checked here: a field that is left out would be lost, and the server asks to remove some.
 */
export const addPages =
  (pages: Page[], found: Field[] = []): Command =>
  (form) => {
    if (!pages.length) {
      return form;
    }
    const fields = found.map((field) => ({ ...field, role_id: form.roles[0].id }));
    return { ...form, pages: [...form.pages, ...pages], fields: [...form.fields, ...fields] };
  };

export const renamePage =
  (id: string, name: string): Command =>
  (form) => ({ ...form, pages: form.pages.map((page) => (page.id === id ? { ...page, name } : page)) });

/** One page up or down. Past an end it comes in at the other one. */
export const movePage =
  (id: string, shift: -1 | 1): Command =>
  (form) => {
    const from = form.pages.findIndex((page) => page.id === id);
    if (from < 0 || form.pages.length < 2) {
      return form;
    }
    const pages = [...form.pages];
    const [page] = pages.splice(from, 1);
    pages.splice((from + shift + form.pages.length) % form.pages.length, 0, page);
    return { ...form, pages };
  };

/** Fields that stand only on this page leave with it. */
export function fieldsOnlyOn(form: Form, pageId: string): string[] {
  return form.fields
    .filter((field) => field.places.length && field.places.every((place) => place.page_id === pageId))
    .map((field) => field.id);
}

/** Takes a page with the places on it. */
export const removePage =
  (id: string): Command =>
  (form) => {
    if (!form.pages.some((page) => page.id === id)) {
      return form;
    }
    const without = removeFields(fieldsOnlyOn(form, id))(form);
    return {
      ...without,
      pages: without.pages.filter((page) => page.id !== id),
      fields: without.fields.map((field) =>
        field.places.some((place) => place.page_id === id)
          ? { ...field, places: field.places.filter((place) => place.page_id !== id) }
          : field
      )
    };
  };
