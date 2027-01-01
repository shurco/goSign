import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { shellScreen } from "@/composables/useShell.svelte";
import { ApiError } from "@/services/api";
import { bar, dismiss } from "@/ui/toast.svelte";
import Organizations from "../+page.svelte";
import { button, click, close, open, send, settle, text, type } from "./screen";
import { permissionsOf } from "@/utils/__tests__/permissions";

const switchOrganization = vi.fn(async (_id: string) => true);
const apiGet = vi.fn(async (path: string): Promise<unknown> => ({ data: answers[path] }));
const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
const apiPut = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));

vi.mock("@/utils/auth", () => ({ switchOrganization: (id: string) => switchOrganization(id) }));
vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiGet: (path: string) => apiGet(path),
  apiPost: (path: string, body: unknown) => apiPost(path, body),
  apiPut: (path: string, body: unknown) => apiPut(path, body)
}));

let answers: Record<string, unknown>;

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  dismiss();
  close();
  vi.restoreAllMocks();
});

describe("list", () => {
  const organization = (id: string, current: boolean, role = "viewer") => ({
    id,
    name: `Org ${id}`,
    description: id === "home" ? "Private things" : "",
    role,
    personal: id === "home",
    members_count: 2,
    current,
    created_at: "2026-12-25T00:00:00Z"
  });
  const rows = () => [...document.querySelectorAll("li")];

  beforeEach(async () => {
    answers = {
      "/organizations": { organizations: [organization("home", false), organization("acme", true)] },
      "/users/me": {
        user: { id: "ann" },
        organization: { id: "acme", role: "admin" },
        permissions: permissionsOf("admin")
      }
    };
    // The layout of the application loads the profile, which holds the rights
    await useCurrentUser().loadUserData();
  });

  it("puts the current organization first and marks the personal one", async () => {
    await open(Organizations);

    expect(rows().map((row) => row.querySelector("h2")!.textContent!.trim())).toEqual(["Org acme", "Org home"]);
    expect(rows()[1].textContent).toContain("Personal");
    expect(rows()[0].querySelector('a[href="/organizations/acme"]')).not.toBeNull();
    expect(rows()[1].querySelector("a")).toBeNull();
  });

  it("offers members and changes only of the current organization and by the role in it", async () => {
    const me = answers["/users/me"] as { permissions: string[] };
    me.permissions = permissionsOf("viewer");
    await useCurrentUser().loadUserData();
    await open(Organizations);
    expect(button("Edit")).toBeUndefined();
    expect(document.querySelectorAll('a[href="/organizations/home"]')).toHaveLength(0);
    close();

    answers["/organizations"] = { organizations: [organization("acme", true, "admin")] };
    me.permissions = permissionsOf("admin");
    await useCurrentUser().loadUserData();
    await open(Organizations);
    expect(button("Edit")).toBeDefined();
  });

  it("finds an organization by its name or description", async () => {
    await open(Organizations);
    await type('input[type="search"]', "private");
    expect(rows()).toHaveLength(1);
    await type('input[type="search"]', "nothing like this");

    expect(rows()).toHaveLength(0);
    expect(text()).toContain("Nothing found");
  });

  it("searches and orders in one line, named for a screen reader and without labels on the screen", async () => {
    await open(Organizations);

    const search = document.querySelector('input[type="search"][aria-label="Search organizations"]')!;
    const order = document.querySelector<HTMLSelectElement>('select[aria-label="Order"]')!;
    expect(search.parentElement).toBe(order.parentElement);
    expect(document.querySelector("label[for]")).toBeNull();
    expect([...order.options].map((option) => option.textContent)).toEqual(["Newest first", "By name"]);
  });

  it("switches to another organization and tells when the server refuses", async () => {
    switchOrganization.mockResolvedValueOnce(false);
    await open(Organizations);
    await click("Switch");

    expect(switchOrganization).toHaveBeenCalledExactlyOnceWith("home");
    expect(bar.notice?.message).toBe("The organization was not switched. Try again.");
  });

  it("creates an organization from the button of the shell, after a refused try", async () => {
    apiPost.mockRejectedValueOnce(new ApiError(400, "too long", "validation_failed"));
    await open(Organizations);
    shellScreen().action!.onclick!();
    await settle();

    await send("form");
    expect(apiPost).not.toHaveBeenCalled();
    expect(text()).toContain("Enter the name");

    await type("form input", " Acme ");
    await send("form");
    expect(text()).toContain("Check what you have entered");
    await send("form");

    expect(apiPost).toHaveBeenLastCalledWith("/organizations", { name: "Acme", description: "" });
    expect(document.querySelector("form")).toBeNull();
    expect(apiGet.mock.calls.filter(([path]) => path === "/organizations")).toHaveLength(2);
  });

  it("changes the current organization in its place", async () => {
    answers["/organizations"] = { organizations: [organization("acme", true, "owner")] };
    await open(Organizations);
    await click("Edit");
    expect(text()).toContain("Created");
    await type("li input", "New name");
    await send("li form");

    expect(apiPut).toHaveBeenCalledExactlyOnceWith("/organizations/acme", { name: "New name", description: "" });
    expect(document.querySelector("li form")).toBeNull();
  });
});
