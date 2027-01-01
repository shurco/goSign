package export

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExport_NamesSafe(t *testing.T) {
	const id = "0f8a"
	for text, want := range map[string]string{
		"Lease":              "Lease_0f8a",
		"Договор подряда":    "Договор подряда_0f8a",
		"":                   "file_0f8a",
		"..":                 "file_0f8a",
		"../../etc/passwd":   "_.._etc_passwd_0f8a",
		`..\..\boot.ini`:     `_.._boot.ini_0f8a`,
		`a<b>c:d"e/f\g|h?i*`: "a_b_c_d_e_f_g_h_i__0f8a",
		"tab\there\nand\x00": "tabhereand_0f8a",
		"fdp\u202eexe.pdf":   "fdpexe.pdf_0f8a",
		"CON":                "CON_0f8a", // the id ends the name of the device
		"con.contract":       "_con.contract_0f8a",
		"LPT1 .x":            "_LPT1 .x_0f8a",
		"trailing. . ":       "trailing_0f8a",
		"broken \xff utf-8":  "broken  utf-8_0f8a",
	} {
		if got := entryName(text, id, ""); got != want {
			t.Errorf("entryName(%q) = %q, want %q", text, got, want)
		}
	}

	long := entryName(strings.Repeat("щ", 300), "00000000-0000-0000-0000-000000000000", ".pdf")
	if len(long) > 255 || !utf8.ValidString(long) {
		t.Errorf("a name of %d bytes: %q", len(long), long)
	}
	if entryName("same", "1", "") == entryName("same", "2", "") {
		t.Error("equal names are not told apart")
	}
	for name, want := range map[string][2]string{
		"scan.PDF": {"scan", ".PDF"}, "archive.tar.gz": {"archive.tar", ".gz"}, "no": {"no", ""},
		"a./../b": {"a./../b", ""}, "x.very-long-extension": {"x.very-long-extension", ""},
	} {
		if stem, ext := splitName(name); stem != want[0] || ext != want[1] {
			t.Errorf("splitName(%q) = %q, %q", name, stem, ext)
		}
	}
	for text, want := range map[string]string{"=1+1": "'=1+1", "+1": "'+1", "-1": "'-1", "@x": "'@x", "a=b": "a=b", "": "", "x;=1": "x;'=1", "Ann <a@b.c>": "Ann <a@b.c>"} {
		if got := cell(text); got != want {
			t.Errorf("cell(%q) = %q, want %q", text, got, want)
		}
	}
}
