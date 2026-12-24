// Package file turns a line of a text file into a reading.
//
//   - type: file
//     label: weather
//     path: /data/weather.txt
//     pick: last          # first | last | random
//     regex: '(\d+\.\d) °C' # optional: keep only the first capture group
package file

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"strings"

	"gitlab.com/niharokz/bezel/internal/plugin"
)

func init() { plugin.Register("file", New) }

type File struct {
	path, pick, label string
	re                *regexp.Regexp
	opts              plugin.Options
}

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
	if err := o.Require("path"); err != nil {
		return nil, err
	}
	f := &File{path: o.String("path", ""), pick: o.String("pick", "first"), label: env.Label, opts: o}
	if f.label == "" {
		return nil, fmt.Errorf("label is required")
	}
	switch f.pick {
	case "first", "last", "random":
	default:
		return nil, fmt.Errorf("pick must be first, last or random")
	}
	if r := o.String("regex", ""); r != "" {
		re, err := regexp.Compile(r)
		if err != nil {
			return nil, fmt.Errorf("regex: %w", err)
		}
		f.re = re
	}
	return f, nil
}

func (f *File) Collect(ctx context.Context) ([]plugin.Reading, error) {
	lines, err := Lines(f.path)
	if err != nil {
		return nil, err
	}
	if f.re != nil {
		var keep []string
		for _, l := range lines {
			if m := f.re.FindStringSubmatch(l); m != nil {
				if len(m) > 1 {
					keep = append(keep, m[1])
				} else {
					keep = append(keep, m[0])
				}
			}
		}
		lines = keep
	}
	if len(lines) == 0 {
		return []plugin.Reading{{Label: f.label, Value: "N/A"}}, nil
	}
	v := lines[0]
	switch f.pick {
	case "last":
		v = lines[len(lines)-1]
	case "random":
		v = lines[rand.IntN(len(lines))]
	}
	return []plugin.Reading{{Label: f.label, Value: v, State: plugin.StateFor(v, f.opts)}}, nil
}

// Lines returns the non-empty lines of a file, trimmed.
func Lines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out, nil
}
