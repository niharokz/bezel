// Package exec runs a command and shows its output as a reading.
//
//   - type: exec
//     label: certs
//     command: ["/scripts/cert-days.sh", "example.com"]
//     timeout: 5s
//     warn_below: 14
//
// The command runs directly (no shell). It may print plain text (the first
// line becomes the value) or JSON: {"value": "...", "state": "ok"} or a list
// of {"label", "value", "state"} objects for several rows.
package exec

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	osexec "os/exec"
	"strings"
	"time"

	"gitlab.com/niharokz/bezel/internal/plugin"
)

func init() { plugin.Register("exec", New) }

type Exec struct {
	argv    []string
	label   string
	timeout time.Duration
	opts    plugin.Options
}

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
	argv := o.Strings("command")
	if len(argv) == 0 {
		return nil, fmt.Errorf("command is required, as a list: [\"/path/to/script\", \"arg\"]")
	}
	t, err := o.Duration("timeout", 5*time.Second)
	if err != nil {
		return nil, err
	}
	e := &Exec{argv: argv, label: env.Label, timeout: t, opts: o}
	if e.label == "" {
		e.label = argv[0]
	}
	return e, nil
}

func (e *Exec) Collect(ctx context.Context) ([]plugin.Reading, error) {
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	var out bytes.Buffer
	cmd := osexec.CommandContext(ctx, e.argv[0], e.argv[1:]...)
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w", e.argv[0], err)
	}
	return Parse(out.Bytes(), e.label, e.opts), nil
}

// Parse reads plain text or JSON output into readings (shared with the http plugin).
func Parse(b []byte, label string, o plugin.Options) []plugin.Reading {
	b = bytes.TrimSpace(b)
	var list []plugin.Reading
	if len(b) > 0 && b[0] == '[' && json.Unmarshal(b, &list) == nil {
		return list
	}
	var one plugin.Reading
	if len(b) > 0 && b[0] == '{' && json.Unmarshal(b, &one) == nil && one.Value != "" {
		if one.Label == "" {
			one.Label = label
		}
		if one.State == "" {
			one.State = plugin.StateFor(one.Value, o)
		}
		return []plugin.Reading{one}
	}
	v, _, _ := strings.Cut(string(b), "\n")
	v = strings.TrimSpace(v)
	if v == "" {
		v = "N/A"
	}
	return []plugin.Reading{{Label: label, Value: v, State: plugin.StateFor(v, o)}}
}
