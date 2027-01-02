import { createRawSnippet, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import GuestShell from "../GuestShell.svelte";
import Screen from "@/portal/Screen.svelte";
import SourceLink from "../SourceLink.svelte";

let shown: ReturnType<typeof mount>;

afterEach(() => {
  unmount(shown);
  document.head.innerHTML = "";
  document.body.innerHTML = "";
});

/** What the server puts into every page, see internal/web */
function served(): void {
  document.head.innerHTML =
    '<meta name="firmisto-source" content="https://git.example.com/fork" data-version="v1.2.3">';
}

describe("the source code link", () => {
  it("leads to the source of this build and tells its version", () => {
    served();
    shown = mount(SourceLink, { target: document.body });

    const link = document.querySelector("a")!;
    expect(link.href).toBe("https://git.example.com/fork");
    expect(link.target).toBe("_blank");
    expect(link.textContent).toBe("Source code");
    expect(document.body.textContent?.replace(/\s+/g, " ").trim()).toBe("Source code v1.2.3");
  });

  it("is on the screens of a guest", () => {
    served();
    shown = mount(GuestShell, { target: document.body });

    expect(document.querySelector('a[href="https://git.example.com/fork"]')).not.toBeNull();
  });

  it("is on the screens of a signer", () => {
    served();
    const children = createRawSnippet(() => ({ render: () => "<h1>Contract</h1>" }));
    shown = mount(Screen, { target: document.body, props: { tone: "plain", sender: "Acme", children } });

    expect(document.querySelector('a[href="https://git.example.com/fork"]')).not.toBeNull();
  });

  it("is absent where no server has said where the source is", () => {
    shown = mount(SourceLink, { target: document.body });

    expect(document.querySelector("a")).toBeNull();
  });
});
