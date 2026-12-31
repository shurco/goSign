// The name of the template is the title of its form, so that undo and saving cover it.
import type { Command } from "./fields";

export const updateTitle =
  (title: string): Command =>
  (form) =>
    title === form.title ? form : { ...form, title };
