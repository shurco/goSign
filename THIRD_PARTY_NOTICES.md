# Third-party notices

Firmisto is distributed under the license in [LICENSE](LICENSE). It also comes with the
third-party material listed below, under its own licenses: files in this repository, and
the libraries that are built into the programs and into the web app.

The images carry this file and the license texts in `/usr/share/licenses/firmisto/`, the folder
`licenses/` there under the name `third-party/`. The release archives carry both under the names
of the repository.

## Liberation Sans

Files: `LiberationSans-Regular.ttf`, `LiberationSans-Bold.ttf`,
`LiberationSans-Italic.ttf` and `LiberationSans-BoldItalic.ttf` in
`internal/assets/fonts/`, unmodified.

- Version: 2.1.5, https://github.com/liberationfonts/liberation-fonts/releases/tag/2.1.5
- Archive: https://github.com/liberationfonts/liberation-fonts/files/7261482/liberation-fonts-ttf-2.1.5.tar.gz
- SHA-256 of the archive: `7191c669bf38899f73a2094ed00f7b800553364f90e2637010a69c0e268f25d0`
- SHA-256 of `LiberationSans-Regular.ttf`: `76d04c18ea243f426b7de1f3ad208e927008f961dc5945e5aad352d0dfde8ee8`
- SHA-256 of `LiberationSans-Bold.ttf`: `788abee4c806d660e8aee46689dd8540cd4bb98da03dcc9d171ce3efd99a9173`
- SHA-256 of `LiberationSans-Italic.ttf`: `e5bae5c4cde31f22142753855f4f8fb86da6ff39955ed3c0a11248b0d16948b0`
- SHA-256 of `LiberationSans-BoldItalic.ttf`: `698da70fc191cc5f33ad4d6d3fe830fe4624b898ea2e3169955928b7c491f1ee`

License: SIL Open Font License 1.1. The full text is in `LICENSE-LiberationSans.txt`
next to the font files. The fonts are built into the server and the worker, and both images
carry this text in `/usr/share/licenses/firmisto/`.

## Golos Text and Sofia Sans Extra Condensed in the page of signatures

Files: `GolosText-Regular.ttf`, `GolosText-Medium.ttf` and
`SofiaSansExtraCondensed-ExtraBold.ttf` in `internal/assets/fonts/`, modified. They are made from
the WOFF2 files of the web app (see below): each set of letters is fixed at one weight (400, 500,
800), loses its hinting and layout tables, and the Latin, extended Latin and Cyrillic sets are
merged into one TrueType file. In the Sofia Sans file the Cyrillic letters point to the Russian
glyphs: the font draws Bulgarian ones unless a text is marked as Russian, and a PDF has no such
mark.

To make them again, with fonttools 4.69.1 and brotli 1.2.1:

```sh
python3 -I scripts/pdf_fonts.py web/private/src/lib/assets/fonts internal/assets/fonts
```

- SHA-256 of `GolosText-Regular.ttf`: `60995e63d028a51d46cf2475e0c26993c42326f28cb6c4f45fdbe1a738352849`
- SHA-256 of `GolosText-Medium.ttf`: `b904dca256a9f6413971e26c1abc927b29797491dd3f6a5c88981bfbaee00c9b`
- SHA-256 of `SofiaSansExtraCondensed-ExtraBold.ttf`: `1e11918585847e9ee7583e66a947d992b8bf4cda65e9602c2a24cfcdf2e683df`

License: SIL Open Font License 1.1, no Reserved Font Names. The texts are
`OFL-GolosText.txt` and `OFL-SofiaSansExtraCondensed.txt` next to the font files, and the server
and worker images carry them in `/usr/share/licenses/firmisto/`.

## Fonts of the web app

Files: `web/private/src/lib/assets/fonts/`. License of all three: SIL Open Font License 1.1, the
texts are the `OFL-*.txt` files next to the fonts. The web app serves the fonts itself, and its
image carries these texts in `/usr/share/licenses/firmisto/`.

| Font | Files | Source |
| --- | --- | --- |
| [Golos Text](https://github.com/googlefonts/golos-text) | `golos-text-*.woff2`: Latin, extended Latin, Cyrillic, unmodified | npm package `@fontsource-variable/golos-text` 6.0.1 |
| [Sofia Sans Extra Condensed](https://github.com/lettersoup/Sofia-Sans) | `sofia-sans-extra-condensed-*.woff2`: the same three sets, unmodified | npm package `@fontsource-variable/sofia-sans-extra-condensed` 6.0.1 |
| Marck Script | `marck-script.woff2`: the whole font, only compressed to WOFF2 | `ofl/marckscript/MarckScript-Regular.ttf` of https://github.com/google/fonts at `90abd17b4f97671435798b6147b698aa9087612f` |

"Marck Script" is a Reserved Font Name: do not replace the file with a subset under this name.

- SHA-256 of `golos-text-6.0.1.tgz`: `570bf7b6c6ed6f5a87002bee6d03de752b0331040145b7c16b6bd32e6b6e6de0`
- SHA-256 of `sofia-sans-extra-condensed-6.0.1.tgz`: `8e595db0cfb4de34b75a8714cd9fc800686d4036700a6f7a12ac41c72b26c1cd`
- SHA-256 of `MarckScript-Regular.ttf`: `504de8cc6f919163bc9afb67b9bc208d258230c5e8d00cb82ec52474f9fafc3b`

## Go modules in the programs

[`licenses/go.csv`](licenses/go.csv) lists every Go package that brings its own license into the
server and the worker, with that license. The texts, and the NOTICE files where a module has one,
are in [`licenses/go/`](licenses/go/) under the same paths. Both are written by
`./scripts/licenses --write`, and CI fails when they differ from what the programs are built from.
The Go runtime and standard library are in the programs too, under BSD-3-Clause:
`licenses/go-runtime.txt`.

## npm packages in the web app

[`licenses/npm.csv`](licenses/npm.csv) lists the npm packages whose code is in the built web app,
and [`licenses/npm/`](licenses/npm/) has their license texts. The same script writes both.

The app also has a few lines that Vite adds to load its parts (MIT):

```text
Copyright (c) 2019-present, VoidZero Inc. and Vite contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## PDF libraries in the programs

The libraries that work with PDF files, signatures and certificates, with their versions. Their
texts are the ones of `licenses/go/`.

| Library | Version | License | Text |
| --- | --- | --- | --- |
| [go-pdfium](https://github.com/klippa-app/go-pdfium) | 1.22.0 | MIT | `licenses/go/github.com/klippa-app/go-pdfium/LICENSE` |
| [PDFium](https://pdfium.googlesource.com/pdfium/) | chromium/8111 | BSD-3-Clause and Apache-2.0 | `licenses/pdfium/pdfium.txt` |
| [wazero](https://github.com/tetratelabs/wazero) | 1.12.0 | Apache-2.0 | `licenses/go/github.com/tetratelabs/wazero/` |
| [pdfsign](https://github.com/digitorus/pdfsign) | 1.0.1 | BSD-2-Clause | `licenses/go/github.com/digitorus/pdfsign/LICENSE` |
| [go-pkcs12](https://github.com/SSLMate/go-pkcs12) | 0.8.0, changed | BSD-3-Clause | `licenses/go/software.sslmate.com/src/go-pkcs12/LICENSE` |
| [pkcs7](https://github.com/digitorus/pkcs7) | d678ea5ea03f, changed | MIT | `licenses/go/github.com/digitorus/pkcs7/LICENSE` |
| [go-crypto](https://github.com/ProtonMail/go-crypto), its `brainpool` package | 1.5.2 | BSD-3-Clause | `licenses/go/github.com/ProtonMail/go-crypto/brainpool/LICENSE` |

PDFium is a WebAssembly file that comes with go-pdfium, built from
https://github.com/jerbob92/pdfium-binaries (branch `wasm-standalone`). It contains further
libraries. Their license texts are in `licenses/pdfium/`, taken from `pdfium-wasm.tgz` of
https://github.com/bblanchon/pdfium-binaries/releases/tag/chromium%2F8111, the release of
the same PDFium revision: Abseil, AGG, Dragonbox, fast_float, FreeType, HarfBuzz, Highway,
ICU, Little CMS, libjpeg-turbo, OpenJPEG, libpng, simdutf and zlib.

This software is based in part on the work of the Independent JPEG Group.

Portions of this software are copyright (c) The FreeType Project (www.freetype.org). All
rights reserved.

## File from pdfsign

Source: https://github.com/digitorus/pdfsign, BSD-2-Clause, the text is in
`licenses/go/github.com/digitorus/pdfsign/LICENSE`.

`scripts/dss/Dockerfile` is derived from `testfiles/dss/Dockerfile.dss` of it.

## go-pkcs12, changed copy

Source: https://github.com/SSLMate/go-pkcs12, version 0.8.0, BSD-3-Clause, the text is in
`third_party/go-pkcs12/LICENSE` and in `licenses/go/software.sslmate.com/src/go-pkcs12/LICENSE`.

The copy is in `third_party/go-pkcs12/`. It differs from the original in two limits for files
that it reads: `limits.go` for the iterations of the key derivation and `rsa.go` for the size
of an RSA key, with the calls and tests that belong to them.

## pkcs7, changed copy

Source: https://github.com/digitorus/pkcs7, version v0.0.0-20260914070511-d678ea5ea03f, MIT, the
text is in `third_party/pkcs7/LICENSE` and in `licenses/go/github.com/digitorus/pkcs7/LICENSE`.

The copy is in `third_party/pkcs7/`, without the `.github` directory. It differs from the
original in five points: `check.go` also accepts an RSA signature whose DigestInfo has no NULL
parameters, with the two calls in `verify.go`, and tells with `Algorithms` which ones it can
check; `pss.go` checks RSASSA-PSS signatures; `brainpool.go` reads certificates with brainpool
keys, for `pkcs7.go` and for others with `ParseCertificate`, and reads no more than 64
certificates of a message, where the original reads any number; `ber.go` exports `BER2DER`; and
`ber.go` reads no more than 32 levels of nesting, where the original reads 500. It also leaves out
what Firmisto does not use: encryption and decryption of CMS (with DES), so `Parse` reads signed data
only, and the tests of those parts and against other programs.

## Tabler Icons

Source: https://github.com/tabler/tabler-icons

Files: the SVG icons in `web/private/src/lib/ui/icons/`, except `folder.svg`, which is our own.
Their paths are the ones of the npm package `@tabler/icons` 3.65.0 or, for `circle-dot`,
`columns-3`, `copy`, `photo`, `rubber-stamp`, `select`, `settings`, `writing-sign` and `calendar`,
2.47.0.

```text
MIT License

Copyright (c) 2020-2026 Paweł Kuna

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Tailwind CSS

Source: https://github.com/tailwindlabs/tailwindcss

File: `web/private/src/lib/ui/reset.css`, the preflight rules of Tailwind CSS 4, shortened.

```text
MIT License

Copyright (c) Tailwind Labs, Inc.

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## GeoLite2

Firmisto does not ship a database of places. If an administrator enters their own MaxMind license
key, the worker downloads GeoLite2 City with it, under the
[GeoLite End User License Agreement](https://www.maxmind.com/en/geolite/eula) that the holder of
the key has accepted. This product includes GeoLite2 data created by MaxMind, available from
https://www.maxmind.com.

## The base of the images

The images are built on [Alpine Linux](https://alpinelinux.org). Its packages keep their own
licenses.
