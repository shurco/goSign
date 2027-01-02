/** The fields of a form of the server settings, and whether they differ from what is saved. */
export function createDraft<T extends Record<string, string | boolean>>(initial: T) {
  const values = $state({ ...initial });
  let saved = $state.raw(JSON.stringify(initial));

  return {
    values,
    get dirty(): boolean {
      return JSON.stringify(values) !== saved;
    },
    /** Takes over what the server has: the form is clean again and the typed secrets are gone */
    reset(next: T): void {
      Object.assign(values, next);
      saved = JSON.stringify(values);
    }
  };
}
