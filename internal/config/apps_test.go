package config

import (
	"strings"
	"testing"
)

const link = "groups:\n  - links:\n      - { label: a, url: \"https://a.example\" }\n"
const login = "auth:\n  enabled: true\n  protect: map\n  password_hash: \"pbkdf2-sha256$1$a$b\"\n"
const appMap = `data:
  - title: Files
    items:
      - { id: notes, name: Notes }
apps:
  - name: Pad
    short: Notepad
    description: "Tabs, folders, colours."
    uses:
      - { data: notes, how: both, note: "every note" }
`

func validate(t *testing.T, src string) error {
	t.Helper()
	c, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return c.Validate()
}

func TestAppsAreOptionalAndMapNeedsLogin(t *testing.T) {
	for name, src := range map[string]string{
		"nothing new":       link,
		"apps, no map":      link + "apps:\n  - { name: Pad }\n",
		"map with a login":  link + login + appMap,
		"what is up":        link + login + appMap + "apps_live: live/apps.json\n",
		"whole page locked": link + strings.Replace(login, "  protect: map\n", "", 1) + appMap,
	} {
		if err := validate(t, src); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAppsMistakes(t *testing.T) {
	for want, src := range map[string]string{
		"need auth.enabled":        link + appMap,
		"protect: map needs data":  link + login,
		"must be page or map":      link + strings.Replace(login, "protect: map", "protect: maps", 1) + appMap,
		"needs apps to show":       link + strings.Replace(login, "map", "page", 1) + "apps_live: live/apps.json\n",
		"it needs auth.enabled":    link + "apps:\n  - { name: Pad }\napps_live: live/apps.json\n",
		"is not in data":           link + login + strings.Replace(appMap, "data: notes", "data: note", 1),
		"reads, writes or both":    link + login + strings.Replace(appMap, "how: both", "how: rw", 1),
		"name \"pad\" is used":     link + "apps:\n  - { name: Pad }\n  - { name: pad }\n",
		"source must start with":   link + "apps:\n  - { name: Pad, source: \"javascript:alert(1)\" }\n",
		"needs auth.enabled: true": link + strings.Replace(login, "enabled: true", "enabled: false", 1) + appMap,
	} {
		if err := validate(t, src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

const liveLink = "groups:\n  - links:\n      - { label: a, url: \"https://a.example\", live: pad }\n"

func TestTheFileInsteadOfDocker(t *testing.T) {
	const file = "apps_live: live/apps.json\n"
	for name, src := range map[string]string{
		"a count without a login":  link + file + "docker: { enabled: true, live: true }\n",
		"a link without a login":   liveLink + file,
		"a plugin without a login": link + file + "plugins:\n  - { type: live, show: backup }\n",
		"after a login":            link + login + appMap + "server: { login_only: [kernel, uptime] }\n",
	} {
		if err := validate(t, src); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for want, src := range map[string]string{
		"read the file of apps_live": liveLink,
		"two ways to check":          strings.Replace(liveLink, "live: pad", "live: pad, probe: \"http://a:1\"", 1) + file,
		"two ways to count":          link + file + "docker: { enabled: true, live: true, proxy: \"http://p:1\" }\n",
		"is not in server.show":      link + login + appMap + "server: { login_only: [network] }\n",
		"is also a ring":             link + login + appMap + "server: { login_only: [memory] }\n",
		"login_only: needs auth":     link + "server: { login_only: [kernel] }\n",
		"needs apps to show it with": link + login + file + "plugins:\n  - { type: live, show: backup, enabled: false }\n",
	} {
		if err := validate(t, src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}
