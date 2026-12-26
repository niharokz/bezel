# Bezel — Architecture

How Bezel is put together, and why. For using it, see the [README](README.md).

## In one picture

```
               config.yml
                   │  (read once at start; validated, or Bezel refuses to start)
                   ▼
┌──────────────────────────── bezel (one Go binary) ────────────────────────────┐
│                                                                               │
│  collector — every `refresh` (default 30s), all in parallel, with a deadline  │
│   ├─ system    /proc, /sys, statfs, uname   → lines, rows, ring percentages   │
│   ├─ docker    GET /containers/json (socket)→ running / total                 │
│   ├─ checks    GET each link's `probe` URL  → up / down                       │
│   ├─ live      the file of `apps_live`      → the same two, without a request │
│   └─ plugins   Collect(ctx) on each         → readings (row or footer)        │
│                          │                                                    │
│                          ▼  snapshot (in memory, behind a RWMutex)            │
│  server                                                                       │
│   ├─ GET /             page with the Status JSON in data-bezel                │
│   ├─ GET /api/status   the same Status JSON                                   │
│   ├─ GET/POST /login, POST /logout   (only when auth is on)                   │
│   │                    the map of apps and data is in Status only with a login │
│   ├─ /manifest.webmanifest, /sw.js, /icons/*, /favicon.svg, /logo  (PWA)      │
│   └─ /static/*         embedded CSS + JS modules                              │
└───────────────────────────────────────────────────────────────────────────────┘
                   │
                   ▼  browser
   theme.js (before paint) → app.js → dial.js · readout.js · apps.js · flip.js ·
                                    checks.js · ui.js · pwa.js
   polls /api/status every `refresh`; checks links itself (no-cors fetch)
```

Requests never trigger collection. They only read the latest snapshot, so a
slow plugin or an unreachable site can't slow the page down.

## Repository layout

```
cmd/bezel/            main: flags, `check`, `hash-password`, `version`, -healthcheck
internal/
  config/             config.yml → Config. Own YAML reader (yaml.go), reflection
                      decoder with unknown-key errors (decode.go), defaults and
                      validation (config.go)
  system/             host vitals from /proc, /sys and syscalls
  docker/             container count over the Docker socket or a socket proxy
  checks/             server-side link probes
  live/               reads and checks the file of apps_live
  plugin/             the plugin contract: Plugin, Reading, Options, registry
  auth/               password hashing, signed sessions, login rate limiting
  server/             collector loop, Status shape, HTTP handlers, PWA, icons
plugins/              built-in plugins, one package each; all/ imports them
web/                  embedded into the binary (go:embed)
  templates/          index.html, login.html, shared parts (logo.html)
  static/css/         themes.css (8 themes), bezel.css (layout + dial)
  static/js/          ES modules (see below)
  static/icons/       Bezel's default app icons
docs/                 plugin guide, screenshots
```

## Design decisions

**No third-party dependencies.** Bezel uses only the Go standard library. A
public homelab tool should be easy to audit and should never break because
something upstream changed. Two consequences:

- *YAML.* `internal/config/yaml.go` reads the subset of YAML a config file
  needs: nested maps, lists, flow `[a, b]` and `{k: v}`, quoted and plain
  scalars, block scalars and comments. Anchors, tags and multiple documents
  are refused with a line number rather than guessed at. The decoder
  reports unknown keys, so typos fail at start-up.
- *Passwords.* PBKDF2-HMAC-SHA256 with 600,000 iterations and a 16-byte salt,
  from `crypto/pbkdf2` (Go 1.24). Stored as
  `pbkdf2-sha256$<iterations>$<salt>$<key>`.

**Collect in the background, serve from memory.** One goroutine per refresh
gathers everything in parallel under a deadline (`refresh − 1s`, at most 15s).
Each plugin runs in its own goroutine with `recover()`, so a broken plugin
shows `N/A` instead of taking Bezel down.

**One data shape out.** `internal/server/status.go` defines `Status`, the only
structure that leaves the server. It is built from config choices and the
snapshot, so nothing reaches a browser that the config didn't ask for. The
page embeds it as a `data-bezel` attribute (not an inline script), which
keeps the Content Security Policy at `script-src 'self'`.

**The look is fixed; content is pluggable.** Plugins return `Reading{Label,
Value, State}`. The front end draws every reading the same way. A plugin
can't add HTML, CSS or JS, so every Bezel looks like Bezel and plugins can't
inject anything into the page.

**Stateless sessions.** The session cookie holds an expiry time and an
HMAC-SHA256 of it, keyed with `auth.secret` and the password hash together, so
a new password ends every session. Nothing is stored server-side,
so the container stays read-only. Without a configured secret, a random one
is made at start-up, which logs everyone out on restart (and says so in the
log).

**The map is never sent, not only hidden.** With `auth.protect: map` the page
is open and `gate` lets everybody through; `status()` puts `map` in only for a
valid session. So it is not in the page source or in `/api/status` either. The
config is refused when it has a map but no password.

**What is up comes from a file.** `apps_live` names a small JSON file that
another program writes (`internal/live`; format in the README). Bezel
gets no access to Docker or a deploy tool for it. With `docker.live`, a link's
`live` and the plugin `live`, the same file replaces the Docker socket, the
probes and the folder of backups, so Bezel can run in a network without a way
out. Versions and links are read only for a logged-in visitor. At most 256 KB. Nothing in it is
trusted: states and places come from fixed lists, versions match a pattern,
links are `https`. A missing or old file means "not known", never "up".

**Guessing a password is slow for everybody together.** One password is checked
at a time, and it counts as wrong before the check starts, so many requests at
once get no extra tries. Five per 15 minutes for an IPv4 address or an IPv6
/64 network. After 30 wrong ones from all addresses in 15 minutes each check
takes 2 seconds longer, but nobody is locked out for what others do.

## The front end

Plain ES modules, no build step. The server rewrites `from "./x.js"` to
`from "./x.js?v=<hash>"` at start-up, so an upgrade never mixes old and new
modules, and versioned assets can be cached for a year.

| Module | Job |
|---|---|
| `theme.js` | Classic blocking script in `<head>`: applies the saved or default theme before first paint (no flash) |
| `app.js` | Entry point: builds the stop list from Status, wires everything, polls `/api/status`, keyboard |
| `dial.js` | Geometry (viewBox 640, centred), drawing, turning: click, wheel, drag-the-ring, swipe |
| `readout.js` | What the middle says; fits it inside the inner ring |
| `apps.js` | The other side: the apps' own dial, their texts, and the map with its lines |
| `flip.js` | Turns the dial over: crown, `f`, or a swipe across the middle that it follows |
| `checks.js` | Browser-side link check (`fetch` with `mode: "no-cors"`, 6s timeout) |
| `ui.js` | Clock (configured time zone) and the theme menu |
| `pwa.js` | Service worker registration, Install button, iOS hint |
| `sw.js` | Service worker: caches the shell; network-first for `/` and `/api/status`, falls back to the last copy offline |

### Turning

The dial angle is a registered CSS property (`@property --t`). Turning sets
`--t` and CSS transitions it. Labels counter-rotate by `--t` so they stay
upright. Selecting a stop takes the shortest way round. Dragging the ring sets
`--t` directly, then snaps to the nearest stop.

### Fitting the middle

On desktops and tablets the readout sits inside the innermost vitals ring.
Everything in it is sized in `em` of one variable, `--rf`. After each paint,
`readout.js` sets `--rf` to the design size, measures each line where it
actually sits (logo, name, each spec line, each label–value row, buttons),
finds the corner farthest from the dial's centre, and scales `--rf` down so
that corner lands on the ring. Short lines near the top and bottom don't
waste the room the wide middle needs. On phones the readout moves below the
dial; on short, wide screens (a phone on its side) it moves beside it.

### Small dials

Label text stays at a readable pixel size whatever the dial's size. As the
dial shrinks, labels far from the needle fade out (`.small`, `.tiny`,
`.compact`), so the stops near the needle never collide.

## Checks: browser and server

Each link can be checked two ways, and either one counts:

1. **Browser** (`check: browser`, the default for web links). The visitor's
   browser fetches the URL with `no-cors`. An opaque reply still proves the
   site answered and gives a real response time *from the visitor*. Some
   sites refuse this (for example a strict `Cross-Origin-Resource-Policy`).
2. **Server** (`probe: http://app:8080`). Bezel requests the address from
   inside your network each refresh. Any HTTP status below 500 counts as up,
   since a redirect to a login page still means the app is alive. Redirects
   aren't followed.

A link is green if either check succeeds and red only if both fail.

## Security model

- **Exposure is opt-in.** Only readings named in `server.show` and plugins
  you configure are sent. `hostname` and `network` are off by default.
  Plugins report ages and counts, never file names or paths.
- **Headers.** CSP `default-src 'self'; script-src 'self'`, no framing,
  `nosniff`, strict referrer policy. `connect-src` allows `https:`/`http:` only
  so browser checks can reach your links.
- **Login.** Constant-time hash comparison; 5 wrong passwords in 15 minutes
  lock that client out for 15 minutes; failed attempts are slowed by 400ms;
  cross-site form posts are refused (Origin/Referer check) on top of
  `SameSite=Lax`, `HttpOnly`, and `Secure` behind HTTPS.
- **Logos.** An SVG logo is served with a sandboxing CSP, so a malicious SVG
  can't run script.
- **Container.** `scratch` image, runs as UID 65534, `read_only`, `cap_drop:
  ALL`, `no-new-privileges`. The Docker socket is optional and only used to
  list containers; a socket proxy works too.
- **The `exec` plugin** runs whatever command you configure, as Bezel's user,
  without a shell. Only point it at scripts you trust.

## Adding things

- **A theme:** a block in `themes.css`, plus its name in `DarkThemes` or
  `LightThemes` (`internal/config/config.go`) and `THEMES` (`theme.js`).
- **A system reading:** collect it in `internal/system`, add its key to
  `RowKeys` (and `RingKeys` if it has a percentage).
- **A plugin:** see [docs/plugins.md](docs/plugins.md).

## Testing

`go test ./...` covers the YAML reader and validator (including the shipped
example configs), password hashing, sessions and lockout, the CSRF check and
the Kronos log parser. The checks before a release
also run `gofmt` and `go vet`; on GitLab a push starts nothing.
