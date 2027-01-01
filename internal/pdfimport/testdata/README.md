# Files of real writers

Synthetic documents that `writers_test.go` imports. Nobody's data is in them.

| File | Made with |
|---|---|
| `writer-tags.pdf` | LibreOffice Writer 26.8, "Export as PDF" |
| `writer-form.pdf` | LibreOffice Writer 26.8, form controls, exported with "Create PDF form" |
| `chrome-tags.pdf` | headless Google Chrome 159, "Print to PDF". Chrome writes PDF with Skia, as Google Docs does |

Both tag files have the same tags. They embed Liberation fonts, the form also OpenSymbol of LibreOffice.
Check a new file with `pdfinfo`, `pdffonts` and `strings`: the repository is public, so it must not name a
person or a folder, and it must embed free fonts only.
