# Security

## Reporting a problem

Please don't open a public issue for a security problem. Email
**hi@nihars.com** with what you found and how to reproduce it. You'll get a
reply within a few days.

## What Bezel exposes

Bezel's page is often public, so it only sends what `config.yml` asks for:

- the readings listed in `server.show` (`hostname` and `network` are off by
  default),
- your links, minus `lan_only` ones when visiting from outside `lan.hosts`,
- plugin readings, which report ages, counts and states, never file names or
  paths.

`/api/status` returns exactly what the page shows. With `auth.enabled`, it
needs a login too.

## Hardening checklist

- Run the container as shipped: non-root, `read_only`, `cap_drop: [ALL]`,
  `no-new-privileges`.
- Prefer a docker-socket-proxy (containers: read-only) over mounting the
  Docker socket.
- With a password: set `auth.secret`, put Bezel behind HTTPS, and set
  `auth.trust_proxy: true` only when a proxy you control sets the client-IP
  headers.
- Use the `exec` plugin only with scripts you trust; it runs them as Bezel's
  user.
- `ui.google_fonts: false` keeps visitors' browsers from contacting Google.
