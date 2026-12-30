# Third-party notices

goSign is distributed under the license in [LICENSE](LICENSE). The repository also
contains the third-party material listed below, under its own licenses. Go and npm
dependencies that are downloaded at build time are not listed here.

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
next to the font files.

## Liberation fonts in the server image

Files: the Liberation Sans, Serif and Mono fonts in `/usr/share/fonts/liberation/`
of the `gosign-server` image, unmodified. The repository does not contain these
copies: `docker/Dockerfile.server` installs them from Alpine.

- Package: `font-liberation` 2.1.5-r2 from
  https://dl-cdn.alpinelinux.org/alpine/v3.25/main (the Dockerfile does not pin
  the version)
- Upstream: https://github.com/liberationfonts/liberation-fonts, the same 2.1.5
  release as above

License: SIL Open Font License 1.1, the same text as for Liberation Sans above.
The image carries it as `/usr/share/licenses/gosign/LICENSE-LiberationSans.txt`.

## pdfsign

Source: https://github.com/digitorus/pdfsign

Files derived from it or copied from it:

- `pkg/pdf/sign/`
- `fixtures/testfiles/testfile12.pdf`, `testfile14.pdf` and `testfile20.pdf`
- `scripts/dss/Dockerfile`, after `testfiles/dss/Dockerfile.dss`

```text
BSD 2-Clause License

Copyright (c) 2018, Digitorus
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
   list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright notice,
   this list of conditions and the following disclaimer in the documentation
   and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

## Tabler Icons

Source: https://github.com/tabler/tabler-icons

Files: the SVG icons marked with an `icon-tabler` class in
`web/private/src/lib/assets/svg/`.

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
