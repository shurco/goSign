import "vitest/config";
import type { UserConfig } from "vite";
import adapter from "@sveltejs/adapter-static";
import { sveltekit } from "@sveltejs/kit/vite";
import { bundledLicenses } from "./licenses.plugin.ts";

type AppConfig = UserConfig & {
  test?: unknown;
};

const config: AppConfig = {
  server: {
    proxy: {
      // The whole backend API lives under /v1 (SPA routes never start with /v1),
      // so no method-based bypass hacks are needed.
      "/v1": {
        target: "http://localhost:8088/"
      }
    }
  },
  plugins: [
    // Only scripts/licenses sets it
    ...(process.env.LICENSES_DIR ? [bundledLicenses(process.env.LICENSES_DIR)] : []),
    sveltekit({
      compilerOptions: {
        // Force runes mode for the project, except for libraries. Can be removed in svelte 6.
        runes: ({ filename }) => (filename.split(/[/\\]/).includes("node_modules") ? undefined : true)
      },
      adapter: adapter({
        pages: "dist",
        assets: "dist",
        fallback: "index.html"
      }),
      alias: {
        "@": "src/lib"
      }
    })
  ],
  test: {
    expect: { requireAssertions: true },
    projects: [
      {
        extends: "./vite.config.ts",
        test: {
          name: "server",
          environment: "node",
          include: ["src/**/*.{test,spec}.{js,ts}"],
          exclude: ["src/**/*.svelte.{test,spec}.{js,ts}"]
        }
      },
      {
        extends: "./vite.config.ts",
        test: {
          name: "client",
          environment: "jsdom",
          setupFiles: ["src/lib/ui/__tests__/setup.ts"],
          include: ["src/**/*.svelte.{test,spec}.{js,ts}"]
        },
        resolve: {
          conditions: ["browser"]
        }
      }
    ]
  }
};

export default config;
