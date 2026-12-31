// See https://svelte.dev/docs/kit/types#app.d.ts
// for information about these interfaces
declare global {
  namespace App {
    // interface Error {}
    // interface Locals {}
    // interface PageData {}
    interface PageState {
      /** Where the signing page stands, see lib/portal. `review`: entries back to "All correct?" */
      portal?: { step: string; over?: "menu" | "document" | "decline"; review?: number };
    }
    // interface Platform {}
  }
}

export {};
