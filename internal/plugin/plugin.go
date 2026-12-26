// Package plugin is how extra readings get onto the dial.
//
// A plugin turns some source — a log file, an API, a script — into one or
// more Readings. Bezel draws them in the same style as the built-in system
// readings, so plugins can add information but never change the look.
//
// Writing one in Go:
//
//	package weather
//
//	func init() { plugin.Register("weather", New) }
//
//	func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) { ... }
//
// then add a blank import to plugins/all/all.go. No Go? Use the built-in
// "exec", "http" or "file" plugins to turn a script, a JSON endpoint or a
// file into a reading from config.yml alone. See docs/plugins.md.
package plugin

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Reading is one line in the readout: "label   value", with an optional
// state that colours the dot beside it.
type Reading struct {
	Label string `json:"label"`
	Value string `json:"value"`
	State string `json:"state,omitempty"` // ok | warn | bad | ""
}

const (
	OK   = "ok"
	Warn = "warn"
	Bad  = "bad"
)

// Plugin produces readings. Collect is called once per refresh, with a
// deadline; it should return quickly and never panic.
type Plugin interface {
	Collect(ctx context.Context) ([]Reading, error)
}

// Env is what Bezel hands every plugin.
type Env struct {
	Location *time.Location // the configured time zone
	HTTP     *http.Client   // a client with a sensible timeout
	Label    string         // the label from config.yml ("" if not set)
	Live     string         // the file of apps_live ("" if not set)
}

type Factory func(o Options, env Env) (Plugin, error)

var (
	mu       sync.RWMutex
	registry = map[string]Factory{}
)

// Register makes a plugin type available to config.yml. Call it from init().
func Register(typ string, f Factory) {
	mu.Lock()
	defer mu.Unlock()
	if _, dup := registry[typ]; dup {
		panic("plugin: " + typ + " registered twice")
	}
	registry[typ] = f
}

// New builds a configured plugin.
func New(typ string, o Options, env Env) (Plugin, error) {
	mu.RLock()
	f, ok := registry[typ]
	mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown plugin type %q (available: %s)", typ, strings.Join(Types(), ", "))
	}
	if o == nil {
		o = Options{}
	}
	return f(o, env)
}

// Types lists registered plugin types.
func Types() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Options are the plugin's own settings from config.yml.
type Options map[string]any

func (o Options) String(key, def string) string {
	if v, ok := o[key]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return def
}

func (o Options) Int(key string, def int) int {
	switch v := o[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return def
}

func (o Options) Bool(key string, def bool) bool {
	if v, ok := o[key].(bool); ok {
		return v
	}
	return def
}

func (o Options) Duration(key string, def time.Duration) (time.Duration, error) {
	v, ok := o[key]
	if !ok || v == nil {
		return def, nil
	}
	d, err := time.ParseDuration(fmt.Sprint(v))
	if err != nil {
		return 0, fmt.Errorf("%s: expected a duration like 30s or 36h", key)
	}
	return d, nil
}

func (o Options) Strings(key string) []string {
	switch v := o[key].(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			out = append(out, fmt.Sprint(x))
		}
		return out
	case string:
		return []string{v}
	}
	return nil
}

// Require returns an error naming the first missing key.
func (o Options) Require(keys ...string) error {
	for _, k := range keys {
		if s := o.String(k, ""); s == "" {
			return fmt.Errorf("option %q is required", k)
		}
	}
	return nil
}

// Slotter is implemented by plugins that belong somewhere other than the
// readout by default (the quotes plugin lives in the footer).
type Slotter interface{ DefaultSlot() string }

// StateFor colours a numeric value using warn_above / bad_above /
// warn_below / bad_below from the plugin's options. Non-numbers get "".
func StateFor(value string, o Options) string {
	num := ""
	for _, r := range value {
		if (r >= '0' && r <= '9') || r == '.' || (r == '-' && num == "") {
			num += string(r)
		} else if num != "" {
			break
		}
	}
	var v float64
	if _, err := fmt.Sscan(num, &v); err != nil || num == "" {
		return ""
	}
	f := func(key string) (float64, bool) {
		switch x := o[key].(type) {
		case int:
			return float64(x), true
		case float64:
			return x, true
		}
		return 0, false
	}
	if t, ok := f("bad_above"); ok && v > t {
		return Bad
	}
	if t, ok := f("bad_below"); ok && v < t {
		return Bad
	}
	if t, ok := f("warn_above"); ok && v > t {
		return Warn
	}
	if t, ok := f("warn_below"); ok && v < t {
		return Warn
	}
	if _, a := f("warn_above"); a {
		return OK
	}
	if _, b := f("warn_below"); b {
		return OK
	}
	return ""
}
