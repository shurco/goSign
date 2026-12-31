/** The history of the browser as SvelteKit keeps it, reactive, for the tests of the page. */
export const screen = $state<{ state: App.PageState }>({ state: {} });

const entries: App.PageState[] = [{}];

export function pushState(_url: string, state: App.PageState): void {
  entries.push(state);
  screen.state = state;
}

export function replaceState(_url: string, state: App.PageState): void {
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
  entries.length = 1;
  entries[0] = {};
  screen.state = {};
}
