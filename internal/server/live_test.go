package server

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestReadLive(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for name, c := range map[string]struct {
		ago   time.Duration
		state string
		want  string
	}{
		"fresh":           {time.Minute, "sick", "sick"},
		"almost too old":  {4 * time.Minute, "up", "up"},
		"too old":         {6 * time.Minute, "up", "unknown"},
		"from the future": {-time.Hour, "up", "unknown"},
		"a strange state": {0, "<b>", "unknown"},
		"nothing runs":    {time.Hour, "", ""},
	} {
		got, ok := readLive(liveFile(t, fmt.Sprintf(liveApps, now.Add(-c.ago).Unix(), c.state)), now)
		if !ok || got["pad"].State != c.want || got["pad"].Version != "7.7.1" {
			t.Errorf("%s: %+v, want %q", name, got["pad"], c.want)
		}
	}
	bad := `{"v":1,"time":1800000000,"apps":[{"name":"pad","state":"up","version":"1<script>","phone":"` + strings.Repeat("1", 50) + `"}]}`
	if got, ok := readLive(liveFile(t, bad), now); !ok || got["pad"].Version != "" || got["pad"].Phone != "" {
		t.Errorf("a version that is none is shown: %+v", got["pad"])
	}
	for _, body := range []string{"", "{", `{"v":2,"time":1800000000,"apps":[]}`, `[]`, `{"v":1,"apps":"x"}`, `{"v":1}` + strings.Repeat(" ", liveMaxSize)} {
		if _, ok := readLive(liveFile(t, body), now); ok {
			t.Errorf("%.20q is taken as a good file", body)
		}
	}
	if _, ok := readLive(t.TempDir(), now); ok {
		t.Error("a folder is taken as a good file")
	}
	if liveKey(" Photo Album ") != "photo-album" {
		t.Error("the name in the file")
	}
}
