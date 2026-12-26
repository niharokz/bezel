package live

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func file(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "apps.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

var now = time.Unix(1_800_000_000, 0)

func TestApps(t *testing.T) {
	const body = `{"v":1,"time":%d,"containers":{"running":2,"total":3},"backup":1799990000,"apps":[{"name":"pad","state":"%s","version":"7.7.1"}]}`
	for name, c := range map[string]struct {
		ago   time.Duration
		state string
		want  string
		count bool
	}{
		"fresh":           {time.Minute, "sick", "sick", true},
		"almost too old":  {4 * time.Minute, "up", "up", true},
		"too old":         {6 * time.Minute, "up", "unknown", false},
		"from the future": {-time.Hour, "up", "unknown", false},
		"a strange state": {0, "<b>", "unknown", true},
		"nothing runs":    {time.Hour, "", "", false},
	} {
		got, err := Read(file(t, fmt.Sprintf(body, now.Add(-c.ago).Unix(), c.state)), now)
		if err != nil || got.Apps["pad"].State != c.want || got.Apps["pad"].Version != "7.7.1" || got.Old == c.count {
			t.Errorf("%s: %+v %v, want %q", name, got, err, c.want)
		}
		if (got.Containers != nil) != c.count || (c.count && *got.Containers != Count{2, 3}) || got.Backup.Unix() != 1799990000 {
			t.Errorf("%s: the numbers: %+v", name, got)
		}
	}
	if got, _ := Read(file(t, fmt.Sprintf(body, now.Unix(), "up")), now); got.State(" Pad") != Up || got.State("other") != Unknown {
		t.Error("the state of one app")
	}
}

func TestNothingIsTrusted(t *testing.T) {
	bad := `{"v":1,"time":1800000000,"apps":[{"name":"pad","state":"up","version":"1<script>","phone":"` + strings.Repeat("1", 50) + `"}]}`
	if got, err := Read(file(t, bad), now); err != nil || got.Apps["pad"].Version != "" || got.Apps["pad"].Phone != "" {
		t.Errorf("a version that is none is taken: %+v", got.Apps["pad"])
	}
	for _, n := range []string{`"containers":{"running":5,"total":3}`, `"containers":{"running":-1,"total":3}`, `"backup":-5`, `"backup":1800009999`, `"backup":9000000000000000000`, `"containers":null`} {
		got, err := Read(file(t, `{"v":1,"time":1800000000,`+n+`,"apps":[]}`), now)
		if err != nil || got.Containers != nil || !got.Backup.IsZero() {
			t.Errorf("%s is taken: %+v %v", n, got, err)
		}
	}
	for _, body := range []string{"", "{", `{"v":2,"time":1800000000,"apps":[]}`, `[]`, `{"v":1,"apps":"x"}`, `{"v":1}` + strings.Repeat(" ", maxSize)} {
		if _, err := Read(file(t, body), now); err == nil {
			t.Errorf("%.20q is taken as a good file", body)
		}
	}
	for _, p := range []string{t.TempDir(), "/no/such/hunter2"} {
		if _, err := Read(p, now); err == nil || strings.Contains(err.Error(), p) {
			t.Errorf("a folder or no file: %v", err)
		}
	}
	if Key(" Photo Album ") != "photo-album" {
		t.Error("the name in the file")
	}
}
