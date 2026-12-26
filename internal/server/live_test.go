package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitlab.com/niharokz/bezel/internal/auth"
	"gitlab.com/niharokz/bezel/internal/config"
	_ "gitlab.com/niharokz/bezel/plugins/live"
)

const liveApps = `{"v":1,"time":%d,"apps":[
{"name":"pad","state":"%s","version":"7.7.1","phone":"7.7.2","links":[
 {"place":"gitlab","url":"https://gitlab.example/me/pad"},{"place":"github","url":"javascript:alert(1)"},
 {"place":"codeberg","url":"https://user:hunter2@codeberg.example/me/pad"},{"place":"elsewhere","url":"https://elsewhere.example"}]},
{"name":"hiddenother","state":"up","version":"9.9.9","phone":"","links":[]}]}`

func liveFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "apps.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLiveIsOnlyForMembers(t *testing.T) {
	p := liveFile(t, fmt.Sprintf(liveApps, time.Now().Unix(), "up"))
	ts, c := start(t, "map", apps+secretMap+"apps_live: "+p+"\n")
	for _, at := range []string{"/", "/api/status", "/login"} {
		if _, b := get(t, c, ts.URL+at); strings.Contains(b, "7.7.") || strings.Contains(b, "gitlab.example") || strings.Contains(b, `"live"`) || strings.Contains(b, "&#34;live") {
			t.Errorf("%s: a visitor gets what is live", at)
		}
	}
	r, err := c.PostForm(ts.URL+"/login", url.Values{"password": {"correct horse"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	_, b := get(t, c, ts.URL+"/api/status")
	for _, want := range []string{`"state":"up"`, `"version":"7.7.1"`, `"phone":"7.7.2"`, `{"name":"GitLab","url":"https://gitlab.example/me/pad"}`} {
		if !strings.Contains(b, want) {
			t.Errorf("a member does not get %s", want)
		}
	}
	for _, no := range []string{"javascript", "hunter2", "elsewhere", "hiddenother", "9.9.9"} {
		if strings.Contains(b, no) {
			t.Errorf("%q is in the answer", no)
		}
	}
	// the file is replaced while Bezel runs, and may go away
	if err := os.WriteFile(p, []byte(fmt.Sprintf(liveApps, time.Now().Unix(), "down")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, b := get(t, c, ts.URL+"/api/status"); !strings.Contains(b, `"state":"down"`) {
		t.Error("a new state is not seen")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if code, b := get(t, c, ts.URL+"/api/status"); code != 200 || !strings.Contains(b, `"live":{"state":"unknown"}`) {
		t.Errorf("without the file: %d %s", code, b)
	}
}

// without Docker and without a request: the count, a link's state and two
// plugins come from the file; some readings need a login
func TestTheFileInsteadOfDocker(t *testing.T) {
	write := func(p string, at time.Time, state string) {
		body := fmt.Sprintf(`{"v":1,"time":%d,"containers":{"running":7,"total":9},"backup":%d,"apps":[{"name":"photo-box","state":"%s"}]}`,
			at.Unix(), at.Add(-3*time.Hour).Unix(), state)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := liveFile(t, "")
	src := "apps_live: " + p + `
docker: { enabled: true, live: true }
server: { show: [os, kernel, memory, containers], login_only: [kernel, memory], rings: [load] }
groups:
  - links:
      - { label: a, url: "https://a.example", check: none, live: Photo Box }
      - { label: b, url: "https://b.example", check: none, live: nobody }
plugins:
  - { type: live, show: backup }
  - { type: live, show: app, app: photo box, label: box }
auth: { enabled: true, protect: map, password_hash: "HASH" }
` + apps + secretMap
	h, err := auth.HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	c := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(c, []byte(strings.Replace(src, "HASH", h, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(c)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(cfg, "test")
	if err != nil {
		t.Fatal(err)
	}
	if s.col.dock != nil {
		t.Error("it still talks to Docker")
	}
	look := func(member bool) string {
		s.col.collect(context.Background())
		b, _ := json.Marshal(s.status(false, member))
		return string(b)
	}
	has := func(when, b string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(b, w) {
				t.Errorf("%s: no %s in %s", when, w, b)
			}
		}
	}
	write(p, time.Now(), "up")
	b := look(false)
	has("fresh", b, `"docker":{"running":7,"total":9}`, `"value":"7 / 9"`, `"check":"none","server":"up"`, `"check":"none"}`,
		`{"label":"last backup","value":"3h 0m ago","ring":-1,"state":"ok"}`, `{"label":"box","value":"up","ring":-1,"state":"ok"}`, `"key":"os"`)
	for _, no := range []string{`"kernel"`, `"memory"`, "photo-box"} {
		if strings.Contains(b, no) {
			t.Errorf("a visitor gets %s", no)
		}
	}
	has("a member", look(true), `"key":"kernel"`, `"label":"memory"`)
	write(p, time.Now(), "down")
	has("down", look(false), `"server":"down"`, `"value":"down","ring":-1,"state":"bad"`)
	write(p, time.Now().Add(-time.Hour), "up")
	b = look(false)
	has("an old file", b, `{"label":"box","value":"N/A","ring":-1,"state":"warn"}`, `"value":"4h 0m ago","ring":-1,"state":"warn"`)
	if strings.Contains(b, `"docker"`) || strings.Contains(b, `"server":"up"`) {
		t.Errorf("an old file still counts: %s", b)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	has("no file", look(false), `{"label":"last backup","value":"N/A","ring":-1,"state":"warn"}`)
}
