# Plugins

Plugins put extra readings on the dial: a backup's age, last night's jobs, a
value from an API. Bezel draws every reading the same way (a label, a value
and an optional coloured dot), so plugins add information without changing
the look.

```yaml
plugins:
  - type: backups          # required: which plugin
    label: last backup     # the text on the left (each plugin has a default)
    enabled: true          # default true; false keeps the config but skips it
    slot: row              # row (in the middle, default) or footer (the bottom line)
    dir: /backups          # …then the plugin's own options
```

A plugin's reading can carry a **state** that colours its dot: `ok` (green),
`warn` (amber) or `bad` (red). Plugins that read numbers (`http`, `file`,
`exec`) can set it from thresholds:

```yaml
    warn_above: 70      # also: bad_above, warn_below, bad_below
    bad_above: 85
```

If a plugin fails, its row shows `N/A` with an amber dot and the error goes
to Bezel's log. It never stops the page.

Relative paths in plugin options that start with `./` are resolved next to
`config.yml`.

---

## Built-in plugins

### `kronos`: last night's job run

Reads a job log in this shape (Kronos's, but any log like it works):

```
[2026-12-24 03:25:05] [START] [health_website] Create Health Website.
[2026-12-24 03:25:05] [WARN ] [health_website] 'runs' block malformed, ignoring
[2026-12-24 03:25:05] [ OK  ] [health_website] Completed
```

It looks at jobs that ran inside the nightly window and shows e.g.
`12 ok · 1 warn`. A job counts as **ok** if it logged `[ OK ] … Completed`,
**warn** if it also logged a `WARN`, **failed** if it logged `FAIL`/`ERROR`,
and **running** if it started but hasn't finished. Before the window ends it
reports the night before.

| Option | Default | |
|---|---|---|
| `log_dir` | required | folder with the logs |
| `file` | `kronos_%Y%m.log` | file name; `%Y`, `%m`, `%d` are the night's date |
| `window` | `02:00-06:00` | the nightly window, in the configured time zone |
| label | `nightly` | |

### `backups`: age of the newest backup

| Option | Default | |
|---|---|---|
| `dir` | required | folder to search |
| `match` | (any file) | file name pattern, e.g. `*.tar.gz` |
| `depth` | `2` | how many folder levels to look into |
| `warn_after` | `36h` | amber after this long |
| `bad_after` | `72h` | red after this long |
| label | `last backup` | |

Only the age is shown, never file names.

### `live`: the last backup or an app, from the file of `apps_live`

| Option | Default | |
|---|---|---|
| `show` | required | `backup` = the age of the newest backup, `app` = whether an app is up |
| `app` | | with `show: app`: its name in the file, e.g. `photos` |
| `warn_after`, `bad_after` | `36h`, `72h` | for `backup`, as above |
| label | `last backup`, or the app's name | |

Another program writes the file ([its format](../README.md#apps-and-the-map)),
so Bezel needs no folder of backups, no Docker and no network. If the file is
older than 5 minutes, an app is `N/A` and the backup's age is amber.

### `ollama`: the loaded local model

| Option | Default | |
|---|---|---|
| `url` | `http://ollama:11434` | Ollama's address |
| label | `llm` | |

Shows the model name, `idle`, or `offline`.

### `quotes`: a line of the day in the footer

| Option | Default | |
|---|---|---|
| `path` | required | a text or Markdown file, one quote per line |

Markdown headings, `---`, and leading `-`, `>` or `*` are tidied away. Its
slot is `footer` unless you set another.

### `http`: a value from a URL

```yaml
  - type: http
    label: printer
    url: http://octoprint:5000/api/job
    path: progress.completion     # dot path into JSON; numbers index arrays: items.0.name
    format: "{}%"                 # {} is replaced by the value
    headers: { X-Api-Key: "…" }
    warn_above: 90
```

Without `path`, the whole (text) response is the value. Unreachable shows
`offline` in red; HTTP 4xx/5xx shows the status in red.

### `file`: a line from a file

```yaml
  - type: file
    label: weather
    path: /data/weather.txt
    pick: last                    # first (default) | last | random
    regex: '(\d+\.\d) °C'         # optional: keep only the first capture group
```

### `exec`: the output of a script

```yaml
  - type: exec
    label: certs
    command: ["/scripts/cert-days.sh", "example.com"]   # argv list; no shell
    timeout: 5s
    warn_below: 14
```

The script may print plain text (the first line is the value) or JSON:

```json
{"value": "23 days", "state": "ok"}
```

or a list for several rows:

```json
[{"label": "certs", "value": "23 days", "state": "ok"},
 {"label": "domains", "value": "4", "state": ""}]
```

The command runs as Bezel's user, inside its container, without a shell.
Mount your scripts read-only and only run scripts you trust.

---

## Writing a plugin in Go

A plugin is a Go package that registers a factory. It gets its options from
`config.yml` and returns readings each refresh.

```go
// plugins/uptimekuma/uptimekuma.go
package uptimekuma

import (
    "context"
    "fmt"

    "gitlab.com/niharokz/bezel/internal/plugin"
)

func init() { plugin.Register("uptimekuma", New) }

type Kuma struct {
    url, label string
    env        plugin.Env
}

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
    if err := o.Require("url"); err != nil {
        return nil, err // shown at start-up as "plugins[2] (uptimekuma): option "url" is required"
    }
    k := &Kuma{url: o.String("url", ""), label: env.Label, env: env}
    if k.label == "" {
        k.label = "monitors"
    }
    return k, nil
}

func (k *Kuma) Collect(ctx context.Context) ([]plugin.Reading, error) {
    up, total, err := fetch(ctx, k.env.HTTP, k.url) // use ctx: it carries the deadline
    if err != nil {
        return nil, err // Bezel logs it and shows N/A
    }
    state := plugin.OK
    if up < total {
        state = plugin.Warn
    }
    return []plugin.Reading{{Label: k.label, Value: fmt.Sprintf("%d/%d up", up, total), State: state}}, nil
}
```

Then add one line to `plugins/all/all.go`:

```go
_ "gitlab.com/niharokz/bezel/plugins/uptimekuma"
```

and rebuild. `bezel check` lists the plugin types it knows.

**What you get:** `plugin.Options` has `String`, `Int`, `Bool`, `Duration`,
`Strings` and `Require`. `plugin.Env` carries the configured time zone, an
HTTP client with a timeout, and the label from the config.
`plugin.StateFor(value, options)` applies the `warn_above`-style thresholds.
Implement `DefaultSlot() string` returning `"footer"` if your plugin belongs
in the footer.

**Rules of the road:**

- Return quickly and respect `ctx`. Every plugin shares the refresh deadline.
- Don't panic. Bezel recovers, but your row will show `N/A`.
- Return ages, counts and states, not file names, paths, hostnames or
  secrets. Bezel's page is often public.
- Add a test with a sample input. See `plugins/kronos/kronos_test.go`.
