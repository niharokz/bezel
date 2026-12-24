// Package backups shows the age of the newest file in a folder.
// Only the age is shown — never file names or paths.
package backups

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"gitlab.com/niharokz/bezel/internal/plugin"
	"gitlab.com/niharokz/bezel/internal/system"
)

func init() { plugin.Register("backups", New) }

type Backups struct {
	dir, match, label string
	depth             int
	warn, bad         time.Duration
}

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
	if err := o.Require("dir"); err != nil {
		return nil, err
	}
	b := &Backups{dir: filepath.Clean(o.String("dir", "")), match: o.String("match", ""), label: env.Label, depth: o.Int("depth", 2)}
	if b.label == "" {
		b.label = "last backup"
	}
	var err error
	if b.warn, err = o.Duration("warn_after", 36*time.Hour); err != nil {
		return nil, err
	}
	if b.bad, err = o.Duration("bad_after", 72*time.Hour); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *Backups) Collect(ctx context.Context) ([]plugin.Reading, error) {
	var newest time.Time
	base := strings.Count(b.dir, string(filepath.Separator))
	_ = filepath.WalkDir(b.dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return nil
		}
		if e.IsDir() {
			if strings.Count(p, string(filepath.Separator))-base >= b.depth {
				return filepath.SkipDir
			}
			return nil
		}
		if b.match != "" {
			if ok, _ := filepath.Match(b.match, e.Name()); !ok {
				return nil
			}
		}
		if info, err := e.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	if newest.IsZero() {
		return []plugin.Reading{{Label: b.label, Value: "none found", State: plugin.Bad}}, nil
	}
	age := time.Since(newest)
	state := plugin.OK
	switch {
	case age > b.bad:
		state = plugin.Bad
	case age > b.warn:
		state = plugin.Warn
	}
	return []plugin.Reading{{Label: b.label, Value: system.Human(age) + " ago", State: state}}, nil
}
