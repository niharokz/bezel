# Bezel

<img src="assets/logo.svg" width="96" align="right" alt="Bezel logo: a watch bezel with twelve marks and a needle">

**A homelab dashboard you turn, not scroll.**

Bezel shows your server and your links on a single rotary dial. Turn it with a
click, a scroll, a drag or the arrow keys; whatever sits under the needle shows
in the middle: your server's vitals, or a link with a live check of whether
it's up. One small Go binary, one config file, no database, no dependencies.

![Turning the dial, then turning it over to see the apps and the data they use](docs/screenshots/demo.webp)

*Everything in it is made up. To try it yourself with Go 1.24 or newer:
`go run ./cmd/bezel -config docs/demo.yml`, then open `http://localhost:4781`.*

| | |
|---|---|
| ![The server's vitals in the middle](docs/screenshots/dial-dark.webp) | ![The gold theme](docs/screenshots/dial-gold.webp) |
| ![A link stop with a live response time](docs/screenshots/dial-link.webp) | ![The paper theme](docs/screenshots/dial-light.webp) |
| ![The theme menu](docs/screenshots/themes.webp) | ![The password screen](docs/screenshots/login.webp) |

## Features

- **The dial.** Every link and the server itself is a stop. Groups of links
  become arcs. Turn by clicking a label, scrolling, dragging the ring,
  swiping, arrow keys, or typing a stop's first letter.
- **Server vitals.** OS, kernel, CPU, memory, swap, disks, load, CPU use,
  uptime, temperature, processes, network traffic and container count: pick
  which to show and in what order. Up to three rings show load, memory or
  disk at a glance.
- **Live checks, two ways.** The visitor's own browser checks each site and
  shows the response time; Bezel can also check from inside your network,
  for sites that block browser checks or are only reachable internally.
- **Plugins.** Extra readings drawn in the same style: last night's job run,
  backup age, the loaded local AI model, a quote of the day, or anything
  from a JSON URL, a file or a script. [Write your own](docs/plugins.md).
- **Eight themes.** Nimory, AMOLED, Midnight, Ember, Nord (dark) and Paper,
  Gold, Frost (light), plus Auto, which follows the device. Visitors pick;
  you set the default.
- **Your logo.** An emoji (🧊 by default), an image file or an image URL.
  PNG and JPEG logos also become the phone-app icon.
- **A second side.** Turn the dial over like a pocket watch to see your apps:
  what each one does, and, after a login, a map of the data it reads and
  writes.
- **Optional password.** Lock the whole page, or only the map. Salted PBKDF2 hash in the
  config, signed session cookie, rate-limited logins.
- **Installs as an app.** On phones (and desktop Chrome/Edge) Bezel installs
  like a native app and opens offline with the last numbers it saw.
- **Fits every screen.** From a 4K monitor to a small phone. The middle of
  the dial measures itself so the readings always fit inside the ring.
- **Home-network aware.** Show different addresses, or extra admin links,
  when visiting from your LAN.
- **Small and locked down.** A single static binary in a `scratch` image,
  read-only filesystem, no capabilities, a strict Content Security Policy,
  nothing written to disk.

<img src="docs/screenshots/phone.webp" alt="Bezel on a phone" width="300">

## Quick start (Docker)

```sh
git clone https://gitlab.com/niharokz/bezel.git && cd bezel
cp config.example.yml config.yml              # edit: your server name, links, …
cp docker-compose.example.yml docker-compose.yml
docker compose up -d --build
```

Open `http://<server>:4781`. Check your config at any time:

```sh
docker exec bezel /app/bezel check
```

There is also a ready image for 64-bit PCs and servers (amd64). To use it, put
`image: registry.gitlab.com/niharokz/bezel:latest` in place of `build: .`.

### Pointing Bezel at the host

Inside a container, Bezel reads memory, load, uptime and CPU straight from
`/proc` (they are not namespaced). For the rest, mount the host's files
read-only and point `server.paths` / `server.disks` at them. The example
compose file already mounts `/etc/hostname`, `/etc/os-release` and `/` (as
`/host/root`):

```yaml
server:
  disks:
    - { label: disk, path: /host/root }
  paths:
    os_release: /host/os-release
    hostname: /host/hostname
```

To show a container count, set `docker.enabled: true`, mount
`/var/run/docker.sock` read-only and add the host's docker group to the
container (`group_add`). Bezel only ever lists containers. If you'd rather
not give it the socket, point `docker.proxy` at a
[docker-socket-proxy](https://github.com/Tecnativa/docker-socket-proxy)
that allows `CONTAINERS=1` only.

### Without Docker

Download a binary for Linux (amd64, arm64 or armv7) from the
[releases](https://gitlab.com/niharokz/bezel/-/releases), check it against
`SHA256SUMS`, and run it:

```sh
tar -xzf bezel-*-linux-amd64.tar.gz && cd bezel-*-linux-amd64
cp config.example.yml config.yml
./bezel -config config.yml
```

Or build it yourself:

```sh
go build -o bezel ./cmd/bezel     # Go 1.24+, no other dependencies
./bezel -config config.yml
```

## Configuration

Everything lives in one `config.yml`. [`config.example.yml`](config.example.yml)
documents every setting. The short version:

```yaml
title: homelab
logo: { emoji: "🧊" }
theme: { default: auto, dark: nimory, light: paper }

server:
  name: homelab
  show: [os, kernel, cpu, memory, disk, load, uptime, temp]
  rings: [load, memory, disk]

groups:
  - title: on the server, checked live
    links:
      - label: photos
        name: Photos
        url: https://photos.example.com
        description: The family photo library
        probe: http://photos:2283        # checked from inside your network too
  - title: elsewhere
    links:
      - { label: blog, url: "https://example.com", description: Writing }

plugins:
  - { type: backups, label: last backup, dir: /backups }
```

### Apps and the map

`apps` fills the other side of the dial. `description` is for everybody.
`data` and `uses` draw the map, which Bezel sends only after a login:

```yaml
auth: { enabled: true, protect: map, password_hash: "…" }   # the page stays public, the map does not

data:
  - title: On the server
    items:
      - { id: pictures, name: Pictures }

apps:
  - name: Photos
    short: The family album
    description: Keeps every photo of the family, and finds them again.
    uses:
      - { data: pictures, how: both, note: albums }    # how: reads, writes or both
```

#### What is up, and in which version

With `apps_live: live/apps.json`, someone who is logged in also sees beside
each app whether it is up, its version, and links to its code. Visitors get
none of it. Bezel only reads the file; a script or your deploy tool writes it:

```json
{
  "v": 1,
  "time": 1767000000,
  "containers": { "running": 11, "total": 12 },
  "backup": 1766990000,
  "apps": [
    {
      "name": "photos",
      "state": "up",
      "version": "2.1.0",
      "phone": "2.1.0",
      "links": [{ "place": "gitlab", "url": "https://gitlab.com/example/photos" }]
    }
  ]
}
```

- `time`: when it was written, in seconds since 1970. After 5 minutes without
  a new one, the state becomes "not known".
- `containers`, `backup` (when the newest backup was made) can be left out.
- `name`: the app's name in small letters, with `-` for a space.
- `state`: `up`, `starting`, `sick` or `down`; empty for an app that does not
  run on the server.
- `version`, `phone` (the version of its phone app) and `links` can be left
  out. `place` is `gitlab`, `github` or `codeberg`.

Write a new file and rename it over the old one. In Docker, mount the folder
and not the file, or Bezel keeps seeing the old one.

Bezel refuses to start on a mistake and says exactly what's wrong, for
example `groups[0].links[2]: url must start with https://, http:// or mailto:`.
Unknown settings are errors too, so typos don't go unnoticed.

### Password

```sh
docker exec -it bezel /app/bezel hash-password   # type it twice; prints a hash
```

```yaml
auth:
  enabled: true
  password_hash: "pbkdf2-sha256$600000$…"
  secret: "at least 32 random characters"   # keeps people logged in across restarts
  trust_proxy: true                          # behind a reverse proxy
```

Both values can come from the environment instead: `BEZEL_PASSWORD_HASH`,
`BEZEL_AUTH_SECRET`. With auth on, everything except the login page and the
files needed to draw it and install the app requires a session, including
`/api/status`.

### Themes

| Dark | Light |
|---|---|
| `nimory` · `amoled` · `midnight` · `ember` · `nord` | `paper` · `gold` · `frost` |

`theme.default` is what a first-time visitor sees (`auto` follows their
device). Their own pick is remembered in their browser. Press <kbd>t</kbd> to
cycle themes.

### Plugins

| Type | Shows |
|---|---|
| `kronos` | Last night's run of a Kronos-format job log: `12 ok · 1 warn` |
| `backups` | Age of the newest file in a folder, amber/red when it's old |
| `ollama` | The loaded local model, or `idle` |
| `quotes` | A random line from a text file, in the footer |
| `http` | A value from a JSON or text URL |
| `file` | A line from a file |
| `exec` | The output of a script |

See [docs/plugins.md](docs/plugins.md) for every option and for writing your
own in Go. Plugins add readings; the look stays the same.

## Keyboard

| Key | Does |
|---|---|
| <kbd>←</kbd> <kbd>→</kbd> / scroll | Turn the dial |
| <kbd>Enter</kbd> | Open the link under the needle |
| <kbd>c</kbd> | Check this link again (or all, on the server stop) |
| <kbd>t</kbd> | Next theme |
| <kbd>Esc</kbd> | Back to the server stop |
| a letter | Jump to the next stop starting with it |

## API

`GET /api/status` returns everything the page shows, as JSON: the same data,
nothing more. The page polls it every `refresh` interval. `GET /healthz`
answers `ok`.

## Documentation

- [ARCHITECTURE.md](ARCHITECTURE.md): how Bezel is put together
- [docs/plugins.md](docs/plugins.md): plugin reference and writing your own
- [CONTRIBUTING.md](CONTRIBUTING.md): development setup, adding themes
- [SECURITY.md](SECURITY.md): what Bezel exposes and how to report a problem
- [CHANGELOG.md](CHANGELOG.md)

## Mirrors

Developed on [GitLab](https://gitlab.com/niharokz/bezel), mirrored to
[GitHub](https://github.com/niharokz/bezel) and
[Codeberg](https://codeberg.org/niharokz/bezel). Issues and merge requests
are welcome on GitLab.

## License

[MIT](LICENSE) © 2026 Nihar Samantaray
