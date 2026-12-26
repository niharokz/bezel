package server

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/niharokz/bezel/internal/auth"
	"gitlab.com/niharokz/bezel/internal/config"
)

const links = "groups:\n  - links:\n      - { label: a, url: \"https://a.example\", check: none }\n"
const apps = "apps:\n  - name: Pad\n    description: Keeps notes\n"
const secretMap = "    uses:\n      - { data: vault, how: both, note: hiddennote }\ndata:\n  - title: Files\n    items:\n      - { id: vault, name: Hiddenvault }\n"

func start(t *testing.T, protect, body string) (*httptest.Server, *http.Client) {
	t.Helper()
	src := links + body
	if protect != "" {
		h, err := auth.HashPassword("correct horse")
		if err != nil {
			t.Fatal(err)
		}
		src += "auth:\n  enabled: true\n  protect: " + protect + "\n  password_hash: \"" + h + "\"\n"
	}
	p := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(cfg, "test")
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	return ts, &http.Client{Jar: jar}
}

func get(t *testing.T, c *http.Client, u string) (int, string) {
	t.Helper()
	r, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

func TestVisitorNeverGetsTheMap(t *testing.T) {
	ts, c := start(t, "map", apps+secretMap)
	hidden := func(when string) {
		for _, p := range []string{"/", "/api/status", "/login"} {
			code, b := get(t, c, ts.URL+p)
			if code != 200 || strings.Contains(strings.ToLower(b), "hidden"+"vault") || strings.Contains(b, "hiddennote") {
				t.Errorf("%s: %s: code %d, or the map is in it", when, p, code)
			}
		}
		if _, b := get(t, c, ts.URL+"/"); !strings.Contains(b, "Keeps notes") || !strings.Contains(b, `href="/login"`) || strings.Contains(b, `action="/logout"`) {
			t.Errorf("%s: a visitor should get the description and the way to log in", when)
		}
	}
	login := func(pw string) int {
		r, err := c.PostForm(ts.URL+"/login", url.Values{"password": {pw}})
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	hidden("at first")
	if code := login("wrong"); code != 401 {
		t.Errorf("wrong password: %d", code)
	}
	hidden("after a wrong password")
	if code := login("correct horse"); code != 200 {
		t.Errorf("login: %d", code)
	}
	for _, p := range []string{"/", "/api/status"} {
		if _, b := get(t, c, ts.URL+p); !strings.Contains(b, "Hiddenvault") || !strings.Contains(b, "hiddennote") {
			t.Errorf("%s: no map after the login", p)
		}
	}
	if _, b := get(t, c, ts.URL+"/"); !strings.Contains(b, `action="/logout"`) {
		t.Error("no lock button after the login")
	}
	r, err := c.PostForm(ts.URL+"/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	hidden("after the logout")
}

func TestPageLockStillLocksEverything(t *testing.T) {
	ts, c := start(t, "page", apps+secretMap)
	if code, _ := get(t, c, ts.URL+"/api/status"); code != 401 {
		t.Errorf("api: %d", code)
	}
	if _, b := get(t, c, ts.URL+"/"); strings.Contains(b, "Keeps notes") || !strings.Contains(b, "Enter the password") {
		t.Error("the page is open")
	}
}

func TestWithoutAppsNothingIsNew(t *testing.T) {
	ts, c := start(t, "", "")
	_, page := get(t, c, ts.URL+"/")
	_, api := get(t, c, ts.URL+"/api/status")
	for _, w := range []string{`id="appsSide"`, `class="crown`, `href="/login"`} {
		if strings.Contains(page, w) {
			t.Errorf("page has %s", w)
		}
	}
	if strings.Contains(api, `"apps"`) || strings.Contains(api, `"map"`) {
		t.Error("api has apps")
	}
}
