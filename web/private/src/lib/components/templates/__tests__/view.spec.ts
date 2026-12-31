import { describe, expect, it } from "vitest";
import type { Template, TemplateFolder } from "@/models";
import { featuredTemplate, listTemplates, readView, signerSteps, viewHref } from "../view";

const template = (id: string, fields: Partial<Template> = {}) =>
  ({ id, name: id, folder_id: "", created_at: "2026-01-01T00:00:00Z", is_favorite: false, ...fields }) as Template;

const folders = [{ id: "f1", name: "Contracts" }] as TemplateFolder[];
const view = (query: string) => readView(new URLSearchParams(query));
const ids = (templates: Template[], query: string) =>
  listTemplates(templates, folders, view(query)).map((item) => item.id);

describe("the address of the templates screen", () => {
  it("keeps folder, filters, order, search and the open row", () => {
    const state = { folder: "f1", category: "legal", sort: "used", q: "a b&c", open: "t1" } as const;

    expect(view(viewHref(state).split("?")[1])).toEqual(state);
  });

  it("leaves out what is as usual", () => {
    expect(viewHref(view(""))).toBe("/templates");
  });

  it("ignores a category and an order that do not exist", () => {
    expect(view("category=x&sort=y")).toMatchObject({ category: "", sort: "name" });
  });
});

describe("the list", () => {
  const templates = [
    template("b", { category: "Legal", usage_count: 1 }),
    template("a", { created_at: "2026-02-01T00:00:00Z" }),
    template("filed", { folder_id: "f1", category: "legal", usage_count: 9 }),
    template("lost", { folder_id: "gone" })
  ];

  it("has the templates of the folder, and in the root those of a folder that is not there", () => {
    expect(ids(templates, "")).toEqual(["a", "b", "lost"]);
    expect(ids(templates, "folder=f1")).toEqual(["filed"]);
  });

  it("searches every folder", () => {
    expect(ids(templates, "q=FIL")).toEqual(["filed"]);
  });

  it("filters by category and keeps the open row", () => {
    expect(ids(templates, "category=legal")).toEqual(["b"]);
    expect(ids(templates, "category=legal&open=a")).toEqual(["a", "b"]);
  });

  it("orders by date and by use", () => {
    expect(ids(templates, "sort=new")[0]).toBe("a");
    expect(ids(templates, "sort=used")).toEqual(["b", "a", "lost"]);
  });
});

it("features the favorite that was sent most often, or nothing", () => {
  const favorite = (id: string, usage_count: number) => template(id, { is_favorite: true, usage_count });

  expect(featuredTemplate([template("x", { usage_count: 5 }), favorite("y", 1), favorite("z", 3)])?.id).toBe("z");
  expect(featuredTemplate([template("x")])).toBeUndefined();
});

it("draws at most seven signers", () => {
  expect(signerSteps(0)).toHaveLength(0);
  expect(signerSteps(12)).toHaveLength(7);
});
