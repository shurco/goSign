import { SvelteURL } from "svelte/reactivity";

/** The address of the screen, reactive as the one of SvelteKit */
export const address = $state({ url: new SvelteURL("http://localhost/templates") });
