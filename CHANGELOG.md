# Changelog

All notable changes to Bezel. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.0.7] — 2026-12-29

Nothing new to see: the limit for wrong passwords is harder to get around, and the example files have one shape.

### Fixed

- With `auth.trust_proxy` and a proxy that sends only `X-Forwarded-For`, wrong passwords were counted by an address
  that the visitor could choose. Now the last entry counts, the one that the proxy added.

### Changed

- `docker-compose.example.yml`, scripts and `Dockerfile`: a header with the date of the last change, and the same order
  and headings as the other apps. The example keeps small logs.

## [1.0.6] — 2026-12-26

Bezel can now run without Docker access and without internet, and guessing its password got much harder. You log in once more.

### Added
- `docker.live: true`: the container count comes from the file of `apps_live`,
  so the Docker socket is not needed. Also a link's `live` (instead of `probe`)
  and the plugin `live` (last backup, or whether an app is up).
- `server.login_only`: readings that only somebody with a login gets, such as
  `[os, kernel]`.
- The example compose file limits memory, CPU and processes.

### Security
- Built with Go 1.27.5. Go 1.24 gets no fixes any more.
- Many passwords sent at once got more than 5 tries. Now one is checked at a
  time, an IPv6 network (/64) counts as one address, and guessing from many
  addresses together gets slow.
- A new password ends every login. Because of that, everybody logs in once more
  after this update.

## [1.0.5] — 2026-12-26

The README now shows Bezel in motion, and there is a made-up demo to try. The dashboard itself is unchanged.

### Added
- A made-up home server to try both sides of the dial: `docs/demo.yml`. The
  README shows it in motion.

## [1.0.4] — 2026-12-26

Bezel gets a release page for every version, with ready binaries and a container image to try it without building it.

### Added
- A version's tag builds the Linux binaries (amd64, arm64, armv7) with
  `SHA256SUMS`, and the image `registry.gitlab.com/niharokz/bezel` (amd64). The
  release page has its notes; GitHub has a page too, which links to the files.

## [1.0.3] — 2026-12-26

After a login, each app on the second side also shows if it is up, its version, and links to its code.

### Added
- **What is up** (`apps_live`, optional): a small file that another program
  writes. An app that is down turns red on the dial. Visitors get none of it.
  The format is in the README.

## [1.0.2] — 2026-12-26

Bezel has a new logo, which is also its phone icon, and when you change your own logo, visitors see it at once.

### Changed
- The built-in phone icons show the new logo: a watch bezel with a needle. A logo of
  your own (`logo` in `config.yml`) still comes first.

### Fixed
- A changed logo file could stay hidden for up to a day, because browsers kept
  the old picture. It now shows after a restart of Bezel.

## [1.0.1] — 2026-12-26

The dial has a second side: turn it over like a pocket watch to read what each app does, and after a login see which data it uses.

### Added
- **Apps** (`apps`): a second dial with your programs. Visitors read what each
  one does; an app with a `source` gets a link to its code.
- **The map** (`data`, `apps[].uses`): after a login, lines run from the app
  under the needle to the data it reads and writes. Press a piece of data to
  see every app that uses it. It is left out of everything a visitor gets, and
  Bezel does not start when a map is set up without a password.
- `auth.protect: map` keeps the page public and puts only the map behind the
  password. The default, `page`, locks everything, as before.
- Turn the dial over with the crown on its rim, a swipe across the middle, or
  <kbd>f</kbd>. The crown glows when something on the server side wants a look.

### Changed
- The image takes its version from `VERSION`, whatever a compose file says.
- With `apps`, a swipe across the middle turns the dial over instead of moving
  one stop. Without `apps`, nothing changes.

## [1.0.0] — 2026-12-24

First public release. Bezel grew out of the dashboard at home.nihars.com.

### Added
- Release binaries for Linux amd64, arm64 and armv7 with `SHA256SUMS`, and
  a container image at `registry.gitlab.com/niharokz/bezel`.
- The rotary dial: the server and every link are stops; groups of links are
  arcs. Turn by click, scroll, drag, swipe, arrow keys or first letter.
- Server readings from `/proc`, `/sys` and syscalls: OS, kernel, CPU,
  memory, swap, disks, load, CPU use, uptime, temperature, processes,
  network traffic and Docker container count, chosen and ordered in
  `server.show`. Up to three rings (`server.rings`).
- The readout fits itself inside the inner ring at every screen size; on
  phones it sits below the dial, on short wide screens beside it.
- Link checks from the visitor's browser (response time) and from the server
  (`probe`); either one counts.
- Plugins with a small Go interface and seven built-ins: `kronos`, `backups`,
  `ollama`, `quotes`, `http`, `file`, `exec`.
- Eight themes (Nimory, AMOLED, Midnight, Ember, Nord, Paper, Gold, Frost)
  and Auto, with a theme menu next to the clock.
- Logos: emoji (default 🧊), image file or URL; PNG/JPEG logos become the app
  icon.
- Optional password for the whole page: PBKDF2 hashes (`bezel
  hash-password`), signed stateless sessions, login rate limiting, CSRF
  checks.
- Installable as an app (manifest, service worker, icons, Install button,
  iOS hint) with an offline fallback to the last data.
- Home-network awareness: `lan.hosts`, per-link `lan_url` and `lan_only`.
- `bezel check` validates the config; unknown settings are errors.
- Single static binary with no third-party dependencies; `scratch` Docker
  image running as a non-root user; GitLab CI for tests, binaries and images.
