# Changelog

All notable changes to Bezel. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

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
