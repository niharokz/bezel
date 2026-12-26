package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseYAMLShapes(t *testing.T) {
	src := `
# comment
title: "My lab"   # trailing comment
list: [a, "b, c", 3]
nested:
  key: value
  url: https://x.example/#frag
items:
  - name: one
    tags: [x]
  - name: two
plain:
- just
- strings
block: |
  line one
  line two
empty: {}
`
	v, err := parseYAML(src)
	if err != nil {
		t.Fatal(err)
	}
	m := v.(map[string]any)
	if got := m["title"]; got != quoted("My lab") {
		t.Errorf("title = %#v", got)
	}
	if l := m["list"].([]any); len(l) != 3 || l[1] != quoted("b, c") {
		t.Errorf("list = %#v", l)
	}
	if u := m["nested"].(map[string]any)["url"]; u != "https://x.example/#frag" {
		t.Errorf("url = %#v", u)
	}
	items := m["items"].([]any)
	if len(items) != 2 || items[1].(map[string]any)["name"] != "two" {
		t.Errorf("items = %#v", items)
	}
	if p := m["plain"].([]any); len(p) != 2 {
		t.Errorf("plain = %#v", p)
	}
	if b := m["block"]; b != "line one\nline two\n" {
		t.Errorf("block = %#v", b)
	}
}

func TestParseYAMLErrors(t *testing.T) {
	for _, src := range []string{"a: 1\na: 2", "a:\n\tb: 1", "a: &x 1", "a: [1, 2"} {
		if _, err := parseYAML(src); err == nil {
			t.Errorf("expected an error for %q", src)
		}
	}
}

func TestUnknownKeyIsReported(t *testing.T) {
	_, err := Parse("titel: oops\ngroups: []")
	if err == nil || !strings.Contains(err.Error(), "titel") {
		t.Fatalf("want unknown-key error, got %v", err)
	}
}

func TestExampleConfigsLoad(t *testing.T) {
	for _, p := range []string{"../../config.example.yml", "../../docs/demo.yml", "../../deploy/nimory/config.yml"} {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		c, err := Load(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if len(c.Groups) == 0 {
			t.Errorf("%s: no groups", p)
		}
	}
}

func TestValidateCatchesMistakes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.yml")
	os.WriteFile(p, []byte(`
theme: {default: neon}
server: {rings: [load, memory, disk, swap]}
auth: {enabled: true}
groups:
  - links:
      - {label: a, url: "ftp://x"}
      - {label: a, url: "https://y"}
`), 0o600)
	_, err := Load(p)
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"neon", "at most 3 rings", "password_hash", "url must start", "used twice"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %q:\n%v", want, err)
		}
	}
}

func TestPluginOptionsCollectRemainingKeys(t *testing.T) {
	c, err := Parse("groups: []\nplugins:\n  - type: kronos\n    label: nightly\n    log_dir: /logs\n    window: 02:00-06:00\n")
	if err != nil {
		t.Fatal(err)
	}
	p := c.Plugins[0]
	if p.Type != "kronos" || p.Label != "nightly" || p.Options["log_dir"] != "/logs" || p.Options["window"] != "02:00-06:00" {
		t.Errorf("plugin = %#v", p)
	}
}

func TestIsLAN(t *testing.T) {
	c := &Config{LAN: LAN{Hosts: []string{"*.nimory", "home.local"}}}
	for host, want := range map[string]bool{"home.nimory": true, "home.nimory:443": true, "home.local": true, "home.nihars.com": false, "nimory": false} {
		if got := c.IsLAN(host); got != want {
			t.Errorf("IsLAN(%q) = %v", host, got)
		}
	}
}
