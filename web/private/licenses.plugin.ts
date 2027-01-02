import { copyFileSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import type { Plugin } from "vite";

// The folder of the package that a module of node_modules belongs to, with the package inside another one.
const packageFolder = /^(.*\/node_modules\/(?:@[^/]+\/)?[^/]+)\//;

/**
 * Writes the licence texts of the npm packages that are in the built web app: `dir`/npm/<name>/ and the
 * list `dir`/npm.csv. scripts/licenses compares them with the ones in licenses/. It fails on a package
 * without a licence text, as that text has to go with the app.
 */
export function bundledLicenses(dir: string): Plugin {
  return {
    name: "bundled-licenses",
    apply: "build",
    generateBundle(_, bundle) {
      // The build for the server renders the shell of the app and is not shipped.
      if (this.environment.name !== "client") {
        return;
      }
      const folders = new Set<string>();
      for (const chunk of Object.values(bundle)) {
        for (const id of chunk.type === "chunk" ? chunk.moduleIds : []) {
          // Code that a tool adds is a module without a file: "\0name/..."
          const folder = id.startsWith("\0") ? undefined : packageFolder.exec(id)?.[1];
          if (folder) {
            folders.add(folder);
          }
        }
      }

      const list = new Map<string, string>();
      for (const folder of folders) {
        const { name, license } = JSON.parse(readFileSync(join(folder, "package.json"), "utf8"));
        const texts = readdirSync(folder).filter((file) => /^(licen[cs]e|notice|copying)/i.test(file));
        if (texts.length === 0) {
          this.error(`${name}: the package has no licence text`);
        }
        const out = join(dir, "npm", name);
        mkdirSync(out, { recursive: true });
        texts.forEach((file) => copyFileSync(join(folder, file), join(out, file)));
        list.set(name, license);
      }
      const rows = [...list].map(([name, license]) => `${name},${license}\n`).sort();
      writeFileSync(join(dir, "npm.csv"), rows.join(""));
    }
  };
}
