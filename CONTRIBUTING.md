# Contributing to Bezel

Thanks for helping. Bezel is small on purpose; contributions that keep it
small, dependency-free and good-looking are the most welcome.

## Getting set up

You need Go 1.24 or newer. Nothing else.

```sh
git clone https://gitlab.com/niharokz/bezel.git && cd bezel
cp config.example.yml config.yml
go run ./cmd/bezel            # http://localhost:4781
```

On a non-Linux machine the system readings show `N/A`; everything else works.

Before sending a change:

```sh
gofmt -w .
go vet ./...
go test ./...
```

## Ground rules

- **No new dependencies.** Standard library only. If you need something
  bigger, open an issue first.
- **The look is shared.** Plugins and config add content; they don't add
  their own HTML, CSS or JS. Changes to the design should keep working at
  every size, from a 4K monitor to a 360px phone, in all eight themes, with
  reduced motion respected.
- **Public by default.** Bezel pages are often on the open internet. New
  readings that reveal more about a machine (hostnames, IPs, paths, user
  names) must be off unless the user asks for them.
- **Errors say what to do.** A config mistake should name the setting and
  how to fix it.

## Adding a theme

1. Copy a block in `web/static/css/themes.css` and give it a name.
2. Add the name to `DarkThemes` or `LightThemes` in
   `internal/config/config.go`, and to `THEMES` in `web/static/js/theme.js`.
3. Add its background colour to `themeBG` in `internal/server/status.go`
   (used for the app manifest).
4. Check that the three rings are distinguishable (set `--ring1..3` if not)
   and that faint labels stay readable.

## Adding a plugin

See [docs/plugins.md](docs/plugins.md). Put it under `plugins/<name>/`, add a
test with a sample input, register it in `plugins/all/all.go`, and document
its options in `docs/plugins.md` and `config.example.yml`.

## Commits and merge requests

- One logical change per merge request, with a short description of what
  and why, and screenshots for anything visual.
- Add a line under **Unreleased** in `CHANGELOG.md`.
- Issues and merge requests live on GitLab:
  https://gitlab.com/niharokz/bezel. GitHub and Codeberg are mirrors.

## Releases (maintainer)

1. Set `VERSION` and move the **Unreleased** notes to a `## [X.Y.Z] — date`
   section in `CHANGELOG.md`; commit and push `main`.
2. `git tag -a vX.Y.Z -m "Bezel X.Y.Z" && git push origin vX.Y.Z`.

A push starts nothing on GitLab: the maintainer's own server runs the checks
(`gofmt`, `go vet`, `go test`) before a release. The tag pushes the container
image. The binaries are built on that server, or with ▶ on the job
`release-files` (`scripts/build-in-container.sh` inside `docker/builder`, the
`bezel-app` runner), which uploads them with `SHA256SUMS` and creates the
GitLab release. The same build runs anywhere with Docker:

```sh
docker build -t bezel-builder docker/builder
docker run --rm -v "$PWD:/src" -w /src bezel-builder bash scripts/build-in-container.sh
```
