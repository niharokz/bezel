// Package quotes shows a random line from a text or markdown file in the
// footer. Markdown headings, list markers and quote markers are tidied away.
package quotes

import (
	"context"
	"math/rand/v2"
	"strings"

	"gitlab.com/niharokz/bezel/internal/plugin"
	"gitlab.com/niharokz/bezel/plugins/file"
)

func init() { plugin.Register("quotes", New) }

type Quotes struct{ path string }

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
	if err := o.Require("path"); err != nil {
		return nil, err
	}
	return &Quotes{path: o.String("path", "")}, nil
}

func (q *Quotes) DefaultSlot() string { return "footer" }

func (q *Quotes) Collect(ctx context.Context) ([]plugin.Reading, error) {
	lines, err := file.Lines(q.path)
	if err != nil {
		return nil, err
	}
	var keep []string
	for _, l := range lines {
		if strings.HasPrefix(l, "#") || strings.HasPrefix(l, "---") {
			continue
		}
		l = strings.TrimSpace(strings.TrimLeft(l, "->*"))
		if l != "" {
			keep = append(keep, l)
		}
	}
	if len(keep) == 0 {
		return nil, nil
	}
	return []plugin.Reading{{Label: "quote", Value: keep[rand.IntN(len(keep))]}}, nil
}
