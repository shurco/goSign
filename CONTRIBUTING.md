# Contributing

Bug reports, ideas and code are welcome. Before you start on a change, describe it in an [issue](https://github.com/shurco/firmisto/issues) or comment on an existing one.

Please follow the [code of conduct](.github/CODE_OF_CONDUCT.md) in everything you do in the project. Report security problems privately, as [SECURITY.md](.github/SECURITY.md) says.

## Contributor license agreement

A pull request is merged only if its author has signed [CLA.md](CLA.md). You keep the copyright in your code. The agreement lets the owner of the project publish it under `AGPL-3.0-only` and also under commercial terms, and the owner promises that it stays available under `AGPL-3.0-only`.

To sign, open your pull request and add this comment to it, with your own full name:

> I have read CLA.md version 1.0 of Firmisto and I agree to it. My name is <your full name>.

The owner then adds you to [.github/cla-signatures.json](.github/cla-signatures.json) and runs the `cla` check again. The check reads the list of the main branch, so adding yourself in your own pull request does nothing.

## Pull requests and commits

A commit title starts with an emoji, a type and, if useful, a scope:

- ✨ `feat`: new feature
- 🐛 `fix`: bug fix
- ♻️ `refactor`: change that does not affect behaviour
- 📚 `docs`: documentation
- 🧪 `test`: tests
- 🔧 `chore`: build, tools, dependencies

Example: `🐛 fix(ui): correct button alignment on mobile`

A feature or a fix needs unit tests.

## Where the code comes from

These rules apply to everyone who changes the repository, and to code written with AI tools. Fill in the "Provenance" block of the pull request template.

1. You may use open standards (ISO 32000, ISO 19005, ETSI EN 319 1xx, RFC, Unicode, OpenType), code under MIT, BSD, Apache-2.0, ISC or the Unlicense with its notices kept, and your own experiments with files. If you copy code into the repository, add it to [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
2. Do not copy code under GPL, AGPL, LGPL or MPL without a separate decision of the owner. Such programs may run as outside checks in tests.
3. UniDoc source code is forbidden in any form: bought, recovered, from GitHub, from the Go module proxy or from a cache. This also holds for AI tools: keep such folders out of their workspace, index and context.
4. Public UniDoc pages may give you names of features and described behaviour only. Do not take their code examples, API names or texts. The same holds for DocuSeal: do not bring in, translate or rewrite its code.
5. If you have seen the closed source of such a product, tell the owner before you start, and do not write a similar module until the question is settled.
6. An answer of an AI tool is not a source. Find and name the section of the standard or the file of the open library yourself.
7. Do not use decompiled code from any program.
8. Put a short reference to the section next to logic that is not trivial, for example `// EN 319 142-1 V1.2.1, 5.4.2.2: DSS dictionary`. Do not copy the text of a standard into the code.
9. Add a test file with its source, license and SHA-256. A standard and an independent check confirm that the result is right.
10. Add a font or an image only if its license allows distribution, and put the source and the license into `THIRD_PARTY_NOTICES.md` in the same commit.

If you are not sure where something came from, leave it out and ask in an issue.

## Checks

Run these before you commit. From the root of the repository:

```bash
go build ./... && go vet ./...
golangci-lint run
go test ./...
```

Tests that use the database are skipped unless PostgreSQL runs on `localhost:5453`. [docs/TESTING.md](docs/TESTING.md) shows how to start it.

If you changed the web app, run this in `web/private`:

```bash
bun run check
bun run lint
bun run test
bun run build
```

## Other ways to help

1. Give the project a [star on GitHub](https://github.com/shurco/firmisto/stargazers).
2. Tell others about it, for example [on Twitter](https://twitter.com/intent/tweet?text=%E2%9C%8D%EF%B8%8F%20Sign%20documents%20without%20stress%20on%20%23Go%20https%3A%2F%2Fgithub.com%2Fshurco%2Ffirmisto).
3. Write a review or a tutorial on [Medium](https://medium.com/), [Dev.to](https://dev.to/) or your blog.
4. Support the project with a [cup of coffee](https://github.com/sponsors/shurco).
