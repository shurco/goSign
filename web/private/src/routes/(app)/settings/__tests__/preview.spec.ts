import { describe, expect, it } from "vitest";
import { emailPage, fill } from "../emails/preview";

describe("preview of an email", () => {
  const values = { Name: "Ann", Empty: "" };

  it.each([
    ["{{.Name}}, {{ .Empty }}{{- .Unknown -}}", "Ann, {{- .Unknown -}}"],
    ["{{if .Name}}yes{{else}}no{{end}}", "yes"],
    ["{{if .Empty}}yes{{else}}no{{end}}", "no"],
    ["{{if not .Empty}}yes{{end}}", "yes"],
    ["{{if .Empty}}a{{else if .Name}}b{{else}}c{{end}}", "b"],
    ["{{if .Empty}}{{if .Name}}a{{else}}b{{end}}{{end}}c", "c"]
  ])("reads %s", (text, expected) => {
    expect(fill(text, values)).toBe(expected);
  });

  it("puts the text into the frame and escapes the values", () => {
    const page = emailPage('<main>{{template "content" .}}</main>', '{{define "content"}}<p>{{.Name}}</p>{{end}}', {
      Name: "<script>"
    });

    expect(page).toContain("<main><p>&#60;script&#62;</p></main>");
    expect(page).toContain("default-src 'none'");
  });
});
