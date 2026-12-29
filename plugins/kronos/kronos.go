// Package kronos summarises last night's run of a Kronos-style job log.
//
// Log lines look like:
//
//	[2026-12-24 03:25:05] [WARN ] [health_website] 'runs' block malformed
//	[2026-12-24 03:25:05] [ OK  ] [health_website] Completed
//
// The plugin looks at jobs that ran inside a nightly window (02:00–06:00 by
// default) and reports e.g. "12 ok · 1 warn". Any log in this shape works,
// not only Kronos.
package kronos

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gitlab.com/niharokz/bezel/internal/plugin"
)

func init() { plugin.Register("kronos", New) }

type Kronos struct {
	dir, pattern string
	start, end   time.Duration // offsets from midnight
	label        string
	loc          *time.Location
	now          func() time.Time
}

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
	if err := o.Require("log_dir"); err != nil {
		return nil, err
	}
	k := &Kronos{
		dir:     o.String("log_dir", ""),
		pattern: o.String("file", "kronos_%Y%m.log"),
		label:   env.Label,
		loc:     env.Location,
		now:     time.Now,
	}
	if k.label == "" {
		k.label = "nightly"
	}
	if k.loc == nil {
		k.loc = time.Local
	}
	var err error
	if k.start, k.end, err = window(o.String("window", "02:00-06:00")); err != nil {
		return nil, err
	}
	return k, nil
}

func window(s string) (time.Duration, time.Duration, error) {
	a, b, ok := strings.Cut(s, "-")
	ta, err1 := time.Parse("15:04", strings.TrimSpace(a))
	tb, err2 := time.Parse("15:04", strings.TrimSpace(b))
	if !ok || err1 != nil || err2 != nil || !tb.After(ta) {
		return 0, 0, fmt.Errorf("window: expected something like 02:00-06:00, got %q", s)
	}
	at := func(t time.Time) time.Duration {
		return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
	}
	return at(ta), at(tb), nil
}

var lineRE = regexp.MustCompile(`^\[(\d{4}-\d{2}-\d{2}) (\d{2}):(\d{2}):\d{2}\] \[\s*([A-Z]+)\s*\] \[([^\]]+)\] ?(.*)$`)

type job struct{ started, completed, warn, fail bool }

// Collect reads the log of last night and counts the jobs that went well, warned, failed or still run.
func (k *Kronos) Collect(ctx context.Context) ([]plugin.Reading, error) {
	now := k.now().In(k.loc)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, k.loc)
	day := midnight
	if now.Before(midnight.Add(k.end)) {
		day = midnight.AddDate(0, 0, -1) // tonight's run isn't over yet: report last night
	}

	name := strings.NewReplacer("%Y", day.Format("2006"), "%m", day.Format("01"), "%d", day.Format("02")).Replace(k.pattern)
	f, err := os.Open(filepath.Join(k.dir, name))
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	defer f.Close()

	date := day.Format("2006-01-02")
	jobs := map[string]*job{}
	var order []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		m := lineRE.FindStringSubmatch(sc.Text())
		if m == nil || m[1] != date {
			continue
		}
		var hh, mm int
		fmt.Sscan(m[2], &hh)
		fmt.Sscan(m[3], &mm)
		at := time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute
		if at < k.start || at >= k.end {
			continue
		}
		j := jobs[m[5]]
		if j == nil {
			j = &job{}
			jobs[m[5]] = j
			order = append(order, m[5])
		}
		switch m[4] {
		case "START":
			j.started = true
		case "WARN":
			j.warn = true
		case "FAIL", "ERROR", "ERR":
			j.fail = true
		case "OK":
			if strings.TrimSpace(m[6]) == "Completed" {
				j.completed = true
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	var ok, warn, failed, running int
	for _, n := range order {
		j := jobs[n]
		switch {
		case j.fail:
			failed++
		case j.completed && j.warn:
			warn++
		case j.completed:
			ok++
		default:
			running++
		}
	}
	if len(order) == 0 {
		return []plugin.Reading{{Label: k.label, Value: "no run", State: plugin.Warn}}, nil
	}
	var parts []string
	if ok > 0 {
		parts = append(parts, fmt.Sprintf("%d ok", ok))
	}
	if warn > 0 {
		parts = append(parts, fmt.Sprintf("%d warn", warn))
	}
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", failed))
	}
	if running > 0 {
		parts = append(parts, fmt.Sprintf("%d running", running))
	}
	state := plugin.OK
	switch {
	case failed > 0:
		state = plugin.Bad
	case warn > 0 || running > 0:
		state = plugin.Warn
	}
	return []plugin.Reading{{Label: k.label, Value: strings.Join(parts, " · "), State: state}}, nil
}
