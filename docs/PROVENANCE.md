# Where the code and the files of Firmisto come from

Checked on 2027-01-02. Commit numbers are those of this repository. Its history was rewritten once, on
2027-01-02; the numbers from before that day are gone.

## What had to be settled before 1.0

| What | Evidence |
| --- | --- |
| Editor and database schema that resemble DocuSeal | Compared with DocuSeal (`0440880d`) on 2027-01-02, at commit `651e3dd7`, by a mechanical measure (matching runs of tokens and lines, shared names and lists) and by an AI agent that read the strongest matches. No copied code was found in the editor, the signing page or the server. The earlier editor and signing page were replaced. The database schema (`migrations/`) and the field model (`internal/docform`) are our own. The lists of date and number formats stay because they are standard formats, and the names of the field types stay because they are the plain words for what a form asks. Limits: this is not a legal opinion, and the same family of models wrote much of Firmisto and did the reading. Logic ported from another language, paraphrase and a similar look are not detected. The schema and the field model reached their present form after the comparison, and it was not run again on them. |
| Mentions of DocuSeal in `internal/` and `web/private/src/` | Most went with the old editor, screens and signing page (`14eb1a19`, `f465c36a`, `4c96d7ef`). The last comments, in `internal/models/template.go` and `web/private/src/lib/models/index.ts`, were removed with the commit that added this page. `git grep -i docuseal -- internal pkg cmd web/private/src` finds nothing. |
| Design values from Worksection in `web/private/src/lib/assets/styles/tokens.css` | File deleted in `f465c36a`. `git grep -i worksection -- web internal pkg cmd` finds nothing. The values of today are in `web/private/src/lib/ui/tokens.css`. |
| Look of the page of signatures | The old builder, `pkg/pdf/certificate.go`, was deleted in `c867543e`. The new page came in `ce3d35c2` and was drawn again in `d4252d00`. |
| Arial | Replaced by Liberation Sans (SIL OFL 1.1) in `e610790b`. No Arial file is in the tree. The history was rewritten without it on 2027-01-02; closed pull requests and forks on GitHub still hold the old commits. |
| `pkg/pdf/sign` and `pkg/pdf/verify`, once a copy of pdfsign | The copy was deleted in `ca73ddd3` and `pkg/pdf/verify` was written again in `50aa9864`. Sealing uses the module `github.com/digitorus/pdfsign` 1.0.1 (BSD-2-Clause). The notices are in [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md). |
| Icons of the old app in `web/private/src/lib/assets/svg/` | Folder deleted with the old screens (`6bed33f5`, `f465c36a` and the commits before them). The icons of today are listed [below](#pictures-and-other-files). |
| `favicon.ico` | The Vue logo was replaced by our own mark with the commit that added this page. |
| `stamp.png`, `cert-fon.pdf` | Deleted in `c867543e` and `a86d0600`. Nothing replaced them. |
| PDF files and pictures in `fixtures/` | The files of unknown origin were replaced or deleted with the commit that added this page. A test draws `fixtures/files` (see below). `testfile12.pdf` and `testfile14.pdf`, which came with pdfsign, are gone: the tests build their PDF, and the API examples use our sample. |
| GeoLite2 database, once downloaded from `git.io` by default | Not in the repository or the images. The default address is gone, and the commit that added this page also removed the download from an address of the administrator, so the only source is MaxMind with the administrator's own license key. The [GeoLite EULA](https://www.maxmind.com/en/geolite/eula) (updated 2026-02-12, read 2027-01-02) asks for attribution, which the settings page and the notices give, forbids passing the database on without MaxMind's consent, and gives 30 days to destroy an old copy. The worker downloads a new one every Wednesday and Saturday. |
| Go modules and npm packages | `scripts/licenses` fails on a license that is not on its list and on license texts that differ from [`licenses/`](../licenses/). CI runs it (job "Licenses" in `.github/workflows/test.yml`). The texts ship in the images and the release archives. |
| A copy of unipdf | No file and no import of unipdf or UniDoc in the tree or in any commit (`git log --all`). The only mentions are the rule in [CONTRIBUTING](../CONTRIBUTING.md) and its checkbox in the pull request template. A private archive of the owner is outside the repository and was not looked at. |
| Code written by AI agents | The rules are in [CONTRIBUTING](../CONTRIBUTING.md), "Where the code comes from", and they cover AI tools. No lawyer has given an opinion on the rights in such code. The owner decided on 2027-01-01 to go on without one. |

How the template editor and the signing page were written is recorded, in Russian, in
[provenance/editor.md](provenance/editor.md) and [provenance/signing.md](provenance/signing.md).

## Pictures and other files

| Files | Source and license |
| --- | --- |
| `web/private/src/lib/ui/icons/`, except `folder.svg` | [Tabler Icons](https://github.com/tabler/tabler-icons), MIT. The path data of each file equals that of the npm package `@tabler/icons` 3.65.0 or 2.47.0; the notices say which. |
| `web/private/src/lib/ui/icons/folder.svg` | Ours, drawn by hand. |
| `web/private/static/favicon.svg`, `favicon.ico`, `apple-touch-icon.png` | Ours: the mark of Firmisto, a drawing of the project, picked by the owner on 2027-01-02. The PNG images were rendered from the SVG with Chrome. In the small sizes the lines are thicker, and at 16 px the base line sits one unit higher. |
| `web/private/static/sample.pdf`, `sample.png` | Ours: the sample document of an empty cabinet, made with headless Chrome (`6bed33f5`, again in `c19c6ca8`). It embeds Golos Text (SIL OFL 1.1). |
| `web/private/src/lib/assets/fonts/`, `internal/assets/fonts/` | Open fonts, see [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md). |
| `fixtures/files/` | Ours: empty pages of one color with their previews, written by `go test ./internal/testutil -run TestFixtures_Generate -update`. |
| `internal/pdfimport/testdata/` | Ours, synthetic; [its README](../internal/pdfimport/testdata/README.md) says how each was made. They embed free fonts only. |
| `pkg/pdf/preview/testdata/` | Ours: `go test ./pkg/pdf/preview -run TestPreview_MatchesPage -update`. |
| `pkg/pdf/verify/testdata/` | Ours: `pkg/pdf/verify/openssl_test.go` has OpenSSL sign them (flag `-openssl`). |
| `third_party/go-pkcs12/testdata/` | The test keys of go-pkcs12 0.8.0, unchanged, BSD-3-Clause like the module. |
