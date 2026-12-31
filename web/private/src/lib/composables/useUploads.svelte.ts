/** The files that are on their way to the server, and what it has refused of them. */
export function useUploads() {
  let running = $state(0);
  let refused = $state<Record<string, string>>({}); // by field

  return {
    /** Nothing is signed while this holds: the server does not have the file on the screen yet. */
    get busy(): boolean {
      return running > 0;
    },
    /** A refusal blocks nothing: the field keeps the file that it had, or stays empty. */
    get refusals(): string[] {
      return Object.values(refused);
    },
    /** Runs one upload. `send` gives the text of a refusal, or nothing if the server has the file. */
    async run(fieldId: string, send: () => Promise<string | undefined>): Promise<boolean> {
      running++;
      delete refused[fieldId];
      try {
        const why = await send();
        if (why) {
          refused[fieldId] = why;
        }
        return !why;
      } finally {
        running--;
      }
    },
    forget(fieldId: string): void {
      delete refused[fieldId];
    },
    clear(): void {
      refused = {};
    }
  };
}
