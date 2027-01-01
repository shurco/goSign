/** The history of the browser as SvelteKit keeps it, reactive, for the tests of the page. */
export const screen = $state<{ state: App.PageState }>({ state: {} });

const entries: App.PageState[] = [{}];
/** The addresses that the page has given to the history */
export const urls: string[] = [];

export function pushState(url: string, state: App.PageState): void {
  urls.push(url);
  entries.push(state);
  screen.state = state;
}

export function replaceState(url: string, state: App.PageState): void {
  urls.push(url);
  entries[entries.length - 1] = state;
  screen.state = state;
}

export function back(): void {
  if (entries.length > 1) {
    entries.pop();
  }
  screen.state = entries[entries.length - 1];
}

export function go(delta: number): void {
  for (let i = delta; i < 0; i++) {
    back();
  }
}

export function reset(): void {
  urls.length = 0;
  entries.length = 1;
  entries[0] = {};
  screen.state = {};
}
