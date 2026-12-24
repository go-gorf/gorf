# Contributing

Thank you for helping. Issues, ideas and pull requests are all welcome.

## Building and testing

You need Go 1.26 or later and [just](https://just.systems), which runs the
project's recipes. `just` alone lists them.

```bash
just check
```

That is what CI runs: formatting, `go vet`, staticcheck, govulncheck and
the tests with the race detector. `just test` runs the tests alone.

## Sending a change

1. Open an issue first for anything larger than a fix, so that the design
   is agreed before the work.
2. Add tests. Refactoring here leans on them, so behaviour that is not
   tested is not kept. Tests send whole requests through a project, as in
   `viewset_test.go`.
3. Add a line to `CHANGELOG.md` under "Unreleased".
4. Run `just check` and open a pull request against `main`.

## Conventions

- Small functions and small files, split by concern.
- A doc comment on everything exported, and on anything whose name does
  not say it all.
- No package variables that hold state. A project is a value.
- A mistake in how something is set up fails at startup, with a message
  that names what is wrong.
- Errors that reach a client say what the client can act on and nothing
  about the server's insides.

## Documentation

The guide is in `docs/`, built with [Zensical](https://zensical.org), which reads `mkdocs.yml`. Code in the guide is read from
`examples/todo`, which is built and tested, so change the example and the
guide follows. `just docs-serve` shows the site while you write.

## The admin's pages

The admin's front end is a React app in `admin/ui` (TypeScript, Vite),
and the browsable API's page is in the same project, under `src/browse`,
with the same styles. `just admin` builds them into `admin/dist` and
`browse/dist`, which Go embeds and which are committed, because installing a Go module runs no build. Commit the
source and the build together; CI builds the pages again and fails if
they differ. `just admin-dev` serves them with hot reload against
`just example`.

The pages are tested in a browser with [Playwright](https://playwright.dev),
in `admin/ui/e2e`. `just admin-e2e` builds the pages and the todo example,
gives the example a superuser and a database of its own, and clicks
through the admin in Chromium; CI does the same on every push. A change to
what a page does gets a test there. A test finds things as a person would,
by a label or a button's name, and makes its own data, since the tests
share one database. The browsable API's page, `browse/page.html`, is
tested there too.

## The gorf command

`just install` installs `gorf` from your checkout into Go's bin folder
(`go env GOPATH`/bin, which must be on your `PATH`); run it again after a
change. `just manage createsuperuser you@example.com` runs a command of
the example's.

## The architecture diagram

`docs/img/architecture-light.svg` and `architecture-dark.svg` are exported
from `docs/architecture.drawio`. Edit the `.drawio` file in Draw.io, run
`just diagram`, and commit all three. Colours in the file are written
`light-dark(#light, #dark)` so that each has a value for both. A test fails
if an image is not of the file as it stands.

## Releases

A release is a tag `vX.Y.Z` on `main`, with its changes moved from
"Unreleased" to a section of their own in `CHANGELOG.md`. The release
workflow tests the tag and publishes the release with those notes.
