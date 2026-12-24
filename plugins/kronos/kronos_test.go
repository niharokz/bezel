package kronos

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
	_ "time/tzdata"

	"gitlab.com/niharokz/bezel/internal/plugin"
)

// Lines copied from a real Kronos log (trimmed).
const sample = `[2026-12-23 23:47:05] [ OK  ] [kshan_events] Completed
[2026-12-24 01:37:45] [START] [health_website] Create Health Website. (changed: health.md)
[2026-12-24 01:37:45] [ OK  ] [health_website] Completed
[2026-12-24 02:05:05] [START] [untitled_import] Merge untitled inbox notes into note.md.
[2026-12-24 02:05:05] [SKIP ] [untitled_import] No untitled files found
[2026-12-24 02:05:05] [ OK  ] [untitled_import] Completed
[2026-12-24 02:15:05] [START] [inbox_archive] Move inbox files older than 30 days to archive.
[2026-12-24 02:15:05] [ OK  ] [inbox_archive] Archived 1 file(s)
[2026-12-24 02:15:05] [ OK  ] [inbox_archive] Completed
[2026-12-24 03:25:05] [START] [health_website] Create Health Website.
[2026-12-24 03:25:05] [WARN ] [health_website] 'runs' block malformed, ignoring
[2026-12-24 03:25:05] [ OK  ] [health_website] Completed
[2026-12-24 03:55:05] [START] [notes_backup] Backup: notes vault to a tar.gz in paths.backups.
[2026-12-24 03:55:07] [ OK  ] [notes_backup] Completed
[2026-12-24 05:40:05] [START] [nimo_briefing] Queue daily agenda as an Omnimo briefing.
[2026-12-24 05:40:05] [FAIL ] [nimo_briefing] outbox not writable
[2026-12-24 06:20:05] [START] [kshan_weather] Kshan: weather file from open-meteo.
[2026-12-24 06:20:06] [ OK  ] [kshan_weather] Completed
`

func TestNightlySummary(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kronos_202612.log"), []byte(sample), 0o644)
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	p, err := New(plugin.Options{"log_dir": dir}, plugin.Env{Location: loc})
	if err != nil {
		t.Fatal(err)
	}
	k := p.(*Kronos)

	k.now = func() time.Time { return time.Date(2026, 12, 24, 7, 49, 0, 0, loc) }
	r, err := k.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := r[0].Value, "3 ok · 1 warn · 1 failed"; got != want {
		t.Errorf("value = %q, want %q", got, want)
	}
	if r[0].State != plugin.Bad || r[0].Label != "nightly" {
		t.Errorf("reading = %#v", r[0])
	}

	// Before 06:00 the night isn't over, so it reports the night before (none in this file).
	k.now = func() time.Time { return time.Date(2026, 12, 24, 4, 0, 0, 0, loc) }
	r, _ = k.Collect(context.Background())
	if r[0].Value != "no run" {
		t.Errorf("before the window ends: %q", r[0].Value)
	}
}

func TestWindowParsing(t *testing.T) {
	if _, _, err := window("06:00-02:00"); err == nil {
		t.Error("backwards window should fail")
	}
	if a, b, err := window("02:00-06:00"); err != nil || a != 2*time.Hour || b != 6*time.Hour {
		t.Errorf("got %v %v %v", a, b, err)
	}
}
