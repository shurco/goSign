# Contributing

> goSign does not accept code from outside contributors yet. First we need a contributor license agreement (CLA). Until then, please open an [issue](https://github.com/shurco/gosign/issues) with your bug report or idea instead of a pull request.

Before making any changes to this repository, we kindly request you to initiate discussions for proposed changes that do not yet have an associated [issue](https://github.com/shurco/gosign/issues). For [issue](https://github.com/shurco/gosign/issues) that already exist, you may proceed with discussions using our [issue](https://github.com/shurco/gosign/issues) tracker or any other suitable method, in consultation with the repository owners. Your collaboration is greatly appreciated.

Please note: we have a [code of conduct](https://github.com/shurco/gosign/blob/master/.github/CODE_OF_CONDUCT.md), please follow it in all your interactions with the `goSign` project.

## Pull Requests or Commits
Titles always we must use prefix according to below:

> 🔥 Feature, ♻️ Refactor, 🩹 Fix, 🚨 Test, 📚 Doc, 🎨 Style
- 🔥 Feature: Add flow to add person
- ♻️ Refactor: Rename file X to Y
- 🩹 Fix: Improve flow
- 🚨 Test: Validate to add a new person
- 📚 Doc: Translate to Portuguese middleware redirect
- 🎨 Style: Respected pattern Golint

All pull request that contains a feature or fix is mandatory to have unit tests. Your PR is only to be merged if you respect this flow.

## Where the code comes from

These rules apply to everyone who changes the repository, and to code written with AI tools.

- Write the code yourself, or take it from a project with a license compatible with GPL-3.0, such as MIT, BSD, ISC or Apache-2.0. Name the source and keep its copyright notice. If you copy the code into the repository, add it to [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md).
- Do not bring in code from DocuSeal or UniDoc products, and do not translate or rewrite their code for goSign. Those projects have their own license terms.
- Do not use decompiled code from any program.
- Add a font or an image only if its license allows distribution. Put the source and the license into `THIRD_PARTY_NOTICES.md` in the same commit.
- If you are not sure where a piece of code came from, leave it out and ask in an issue.

## Checks

Run these before you commit. From the root of the repository:

```bash
go build ./... && go vet ./...
golangci-lint run
go test ./...
```

`golangci-lint` still reports three old findings, in `server.go`, `worker.go` and `crl.go`. Do not add new ones.

Tests that use the database are skipped unless PostgreSQL runs on `localhost:5453`. [docs/TESTING.md](../docs/TESTING.md) shows how to start it.

If you changed the web app, run this in `web/private`:

```bash
bun run check
bun run lint
bun run test
bun run build
```

# 👍 Contribute

If you want to say **thank you** and/or support the active development of `goSign`:

1. Add a [GitHub Star](https://github.com/shurco/gosign/stargazers) to the project.
2. Tweet about the project [on your Twitter](https://twitter.com/intent/tweet?text=%E2%9C%8D%EF%B8%8F%20Sign%20documents%20without%20stress%20on%20%23Go%20https%3A%2F%2Fgithub.com%2Fshurco%2Fgosign).
3. Write a review or tutorial on [Medium](https://medium.com/), [Dev.to](https://dev.to/) or personal blog.
4. Support the project by donating a [cup of coffee](https://github.com/sponsors/shurco).