// Package live shows one value of the file behind apps_live: the age of the
// newest backup, or whether an app is up. It needs no folder of backups, no
// Docker and no network.
package live

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"gitlab.com/niharokz/bezel/internal/live"
	"gitlab.com/niharokz/bezel/internal/plugin"
	"gitlab.com/niharokz/bezel/internal/system"
)

func init() { plugin.Register("live", New) }

type Live struct {
	path, label, app string // app is empty for the backup
	warn, bad        time.Duration
}

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
	if env.Live == "" {
		return nil, errors.New("needs apps_live, the file it reads")
	}
	p := &Live{path: env.Live, label: env.Label, app: o.String("app", "")}
	switch show := o.String("show", ""); show {
	case "backup":
		if p.app != "" {
			return nil, errors.New(`app: only with show: app`)
		}
		if p.label == "" {
			p.label = "last backup"
		}
	case "app":
		if p.app == "" {
			return nil, errors.New("show: app needs app, a name in the file")
		}
		if p.label == "" {
			p.label = p.app
		}
	default:
		return nil, fmt.Errorf("show: must be backup or app, got %q", show)
	}
	var err error
	if p.warn, err = o.Duration("warn_after", 36*time.Hour); err != nil {
		return nil, err
	}
	if p.bad, err = o.Duration("bad_after", 72*time.Hour); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Live) Collect(context.Context) ([]plugin.Reading, error) {
	now := time.Now()
	f, err := live.Read(p.path, now)
	if err != nil {
		log.Printf("plugin live: %v", err)
		f.Old = true
	}
	r := plugin.Reading{Label: p.label, Value: "N/A", State: plugin.Warn}
	if p.app != "" {
		switch s := f.State(p.app); s {
		case live.Up:
			r.Value, r.State = s, plugin.OK
		case live.Starting:
			r.Value = s
		case live.Sick, live.Down:
			r.Value, r.State = s, plugin.Bad
		}
		return []plugin.Reading{r}, nil
	}
	if f.Backup.IsZero() {
		if !f.Old {
			r.Value, r.State = "none found", plugin.Bad
		}
		return []plugin.Reading{r}, nil
	}
	// the time of a backup stays true in an old file, so its age is shown all the same
	age := max(now.Sub(f.Backup), 0)
	r.Value, r.State = system.Human(age)+" ago", plugin.OK
	switch {
	case age > p.bad:
		r.State = plugin.Bad
	case age > p.warn, f.Old:
		r.State = plugin.Warn
	}
	return []plugin.Reading{r}, nil
}
