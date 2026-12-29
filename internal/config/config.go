// Package config loads and checks config.yml.
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // zone names work on scratch images and bare hosts
)

// Themes that ship with Bezel. The first five are dark, the last three light.
var (
	DarkThemes  = []string{"nimory", "amoled", "midnight", "ember", "nord"}
	LightThemes = []string{"paper", "gold", "frost"}
)

// Readings the built-in system collector can show, in a sensible order.
// "hostname" and "network" are off unless listed, because they say more
// about the machine than most public pages should.
var (
	IdentityKeys = []string{"hostname", "os", "kernel", "cpu"}
	RowKeys      = []string{"memory", "swap", "disk", "load", "cpu_usage", "uptime", "temp", "processes", "network", "containers"}
	RingKeys     = []string{"load", "memory", "disk", "cpu_usage", "swap"}
)

type Config struct {
	Title       string         `yaml:"title"`
	Listen      string         `yaml:"listen"`
	Timezone    string         `yaml:"timezone"`
	Refresh     Duration       `yaml:"refresh"`
	NotFoundURL string         `yaml:"not_found_url"`
	Logo        Logo           `yaml:"logo"`
	Theme       Theme          `yaml:"theme"`
	UI          UI             `yaml:"ui"`
	Server      Server         `yaml:"server"`
	Docker      Docker         `yaml:"docker"`
	Auth        Auth           `yaml:"auth"`
	LAN         LAN            `yaml:"lan"`
	Groups      []Group        `yaml:"groups"`
	Plugins     []PluginConfig `yaml:"plugins"`
	Footer      Footer         `yaml:"footer"`
	Apps        []App          `yaml:"apps"`
	Data        []DataGroup    `yaml:"data"`
	AppsLive    string         `yaml:"apps_live"` // a file that says which apps are up, and their versions

	// Dir is the folder config.yml lives in; relative paths resolve from here.
	Dir      string         `yaml:"-"`
	Location *time.Location `yaml:"-"`
}

type Logo struct {
	Emoji string `yaml:"emoji"` // e.g. "🧊" (the default)
	Image string `yaml:"image"` // a file next to config.yml, e.g. logo/mark.png
	URL   string `yaml:"url"`   // or an image on the web
}

type Theme struct {
	Default string `yaml:"default"` // auto, or one of the theme names
	Dark    string `yaml:"dark"`    // what auto uses when the device is dark
	Light   string `yaml:"light"`   // ... and when it is light
}

type UI struct {
	GoogleFonts bool   `yaml:"google_fonts"` // load Manrope + JetBrains Mono from Google
	Hint        bool   `yaml:"hint"`         // show the "turn the dial" hint
	DateFormat  string `yaml:"clock"`        // "24h" or "12h"
}

type Server struct {
	Name    string   `yaml:"name"`
	Tagline string   `yaml:"tagline"`
	Show    []string `yaml:"show"`
	Rings   []string `yaml:"rings"`
	// LoginOnly are readings of show that only somebody with a login gets.
	LoginOnly []string `yaml:"login_only"`
	Disks     []Disk   `yaml:"disks"`
	Network   string   `yaml:"network_interface"` // "" = all except lo and docker bridges
	Paths     Paths    `yaml:"paths"`
}

type Disk struct {
	Label string `yaml:"label"`
	Path  string `yaml:"path"`
}

// Paths let the collector read the host's files from inside a container.
type Paths struct {
	Proc      string `yaml:"proc"`
	Sys       string `yaml:"sys"`
	OSRelease string `yaml:"os_release"`
	Hostname  string `yaml:"hostname"`
}

type Docker struct {
	Enabled bool   `yaml:"enabled"`
	Socket  string `yaml:"socket"`
	Proxy   string `yaml:"proxy"` // e.g. http://docker-socket-proxy:2375 instead of the socket
	Live    bool   `yaml:"live"`  // count from the file of apps_live: no Docker access at all
}

type Auth struct {
	Enabled      bool   `yaml:"enabled"`
	Protect      string `yaml:"protect"`       // page (default) or map
	PasswordHash string `yaml:"password_hash"` // from `bezel hash-password`
	SessionDays  int    `yaml:"session_days"`
	Secret       string `yaml:"secret"`      // signs session cookies; set it to survive restarts
	TrustProxy   bool   `yaml:"trust_proxy"` // read the client IP from proxy headers
}

type LAN struct {
	Hosts []string `yaml:"hosts"` // e.g. ["*.nimory", "home.local"]
}

type Group struct {
	Title string `yaml:"title"`
	Links []Link `yaml:"links"`
}

type Link struct {
	Label       string `yaml:"label"`       // short text on the dial
	Name        string `yaml:"name"`        // big text in the middle
	URL         string `yaml:"url"`         // where Open goes
	LANURL      string `yaml:"lan_url"`     // used instead of url on the home network
	Description string `yaml:"description"` // one line under the name
	Check       string `yaml:"check"`       // browser | none
	Probe       string `yaml:"probe"`       // URL the server checks from inside, e.g. http://app:8080
	Live        string `yaml:"live"`        // or an app in the file of apps_live: up or down without a request
	LANOnly     bool   `yaml:"lan_only"`    // hide unless visiting from the home network
}

// App is a stop on the other side of the dial: what a program does, and
// which data it reads and writes. Uses is only ever sent after a login.
type App struct {
	Name        string `yaml:"name"`
	Short       string `yaml:"short"`       // a few words, under the name
	Description string `yaml:"description"` // two or three sentences
	Source      string `yaml:"source"`      // where its source code is
	Uses        []Use  `yaml:"uses"`
}

type Use struct {
	Data string `yaml:"data"` // an id from data
	How  string `yaml:"how"`  // reads | writes | both
	Note string `yaml:"note"` // a few words
}

// DataGroup is a titled block of the map.
type DataGroup struct {
	Title string     `yaml:"title"`
	Items []DataItem `yaml:"items"`
}

type DataItem struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name"`
}

// HasMap reports whether there is anything that only a login may show.
func (c *Config) HasMap() bool {
	if len(c.Data) > 0 {
		return true
	}
	return slices.ContainsFunc(c.Apps, func(a App) bool { return len(a.Uses) > 0 })
}

// NeedsLive reports whether a count or a link reads the file of apps_live.
func (c *Config) NeedsLive() bool {
	if c.Docker.Enabled && c.Docker.Live {
		return true
	}
	return slices.ContainsFunc(c.Groups, func(g Group) bool {
		return slices.ContainsFunc(g.Links, func(l Link) bool { return l.Live != "" })
	})
}

type PluginConfig struct {
	Type    string         `yaml:"type"`
	Enabled *bool          `yaml:"enabled"`
	Label   string         `yaml:"label"`
	Slot    string         `yaml:"slot"` // row (default) or footer
	Options map[string]any `yaml:",remain"`
}

func (p PluginConfig) On() bool { return p.Enabled == nil || *p.Enabled }

type Footer struct {
	Text string `yaml:"text"`
}

// Duration reads values like 30s, 5m or 1h.
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(strings.TrimSpace(string(b)))
	if err != nil {
		return fmt.Errorf("expected a duration like 30s or 5m, got %q", string(b))
	}
	d.Duration = v
	return nil
}

// Load reads, defaults and validates a config file.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	c, err := Parse(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.Dir, _ = filepath.Abs(filepath.Dir(path))
	if err := c.finish(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Parse reads config text with defaults applied (no file-system checks).
func Parse(src string) (*Config, error) {
	tree, err := parseYAML(src)
	if err != nil {
		return nil, err
	}
	c := Defaults()
	if err := decode(tree, c); err != nil {
		return nil, err
	}
	return c, nil
}

// Defaults is what Bezel uses for anything config.yml leaves out.
func Defaults() *Config {
	return &Config{
		Title:   "Bezel",
		Listen:  ":4781",
		Refresh: Duration{30 * time.Second},
		Logo:    Logo{},
		Theme:   Theme{Default: "auto", Dark: "nimory", Light: "paper"},
		UI:      UI{GoogleFonts: true, Hint: true, DateFormat: "24h"},
		Server: Server{
			Name:  "server",
			Show:  []string{"os", "kernel", "cpu", "memory", "disk", "load", "uptime", "temp"},
			Rings: []string{"load", "memory", "disk"},
			Paths: Paths{Proc: "/proc", Sys: "/sys", OSRelease: "/etc/os-release", Hostname: "/etc/hostname"},
		},
		Docker: Docker{Enabled: false, Socket: "/var/run/docker.sock"},
		Auth:   Auth{SessionDays: 30, Protect: "page"},
	}
}

func (c *Config) finish() error {
	if v := os.Getenv("BEZEL_PASSWORD_HASH"); v != "" {
		c.Auth.PasswordHash = v
	}
	if v := os.Getenv("BEZEL_AUTH_SECRET"); v != "" {
		c.Auth.Secret = v
	}
	if c.Logo.Emoji == "" && c.Logo.Image == "" && c.Logo.URL == "" {
		c.Logo.Emoji = "🧊"
	}
	if c.Logo.Image != "" && !filepath.IsAbs(c.Logo.Image) {
		c.Logo.Image = filepath.Join(c.Dir, c.Logo.Image)
	}
	if c.Logo.Image != "" {
		if _, err := os.Stat(c.Logo.Image); err != nil {
			return fmt.Errorf("logo.image: %v", err)
		}
	}
	if c.AppsLive != "" && !filepath.IsAbs(c.AppsLive) {
		c.AppsLive = filepath.Join(c.Dir, c.AppsLive)
	}
	for i, p := range c.Plugins {
		for k, v := range p.Options {
			// Relative paths in plugin options resolve next to config.yml.
			if s, ok := v.(string); ok && strings.HasPrefix(s, "./") {
				c.Plugins[i].Options[k] = filepath.Join(c.Dir, s)
			}
		}
	}
	return c.Validate()
}

// Validate checks values and fills in derived defaults.
func (c *Config) Validate() error {
	var errs []string
	bad := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }

	loc := time.Local
	if c.Timezone != "" {
		l, err := time.LoadLocation(c.Timezone)
		if err != nil {
			bad("timezone: unknown zone %q", c.Timezone)
		} else {
			loc = l
		}
	}
	c.Location = loc

	if c.Refresh.Duration < 5*time.Second {
		bad("refresh: must be at least 5s")
	}
	all := append(slices.Clone(DarkThemes), LightThemes...)
	if c.Theme.Default != "auto" && !slices.Contains(all, c.Theme.Default) {
		bad("theme.default: %q is not a theme (auto, %s)", c.Theme.Default, strings.Join(all, ", "))
	}
	if !slices.Contains(all, c.Theme.Dark) {
		bad("theme.dark: %q is not a theme", c.Theme.Dark)
	}
	if !slices.Contains(all, c.Theme.Light) {
		bad("theme.light: %q is not a theme", c.Theme.Light)
	}
	if c.UI.DateFormat != "24h" && c.UI.DateFormat != "12h" {
		bad("ui.clock: use 24h or 12h")
	}

	known := append(slices.Clone(IdentityKeys), RowKeys...)
	for _, k := range c.Server.Show {
		if !slices.Contains(known, k) {
			bad("server.show: unknown reading %q (choose from %s)", k, strings.Join(known, ", "))
		}
	}
	if len(c.Server.Rings) > 3 {
		bad("server.rings: at most 3 rings fit inside the dial")
	}
	for _, k := range c.Server.Rings {
		if !slices.Contains(RingKeys, k) {
			bad("server.rings: %q can't be a ring (choose from %s)", k, strings.Join(RingKeys, ", "))
		}
	}
	for _, k := range c.Server.LoginOnly {
		switch {
		case !slices.Contains(c.Server.Show, k):
			bad("server.login_only: %q is not in server.show", k)
		case slices.Contains(c.Server.Rings, k):
			bad("server.login_only: %q is also a ring, which everybody sees", k)
		}
	}
	if len(c.Server.LoginOnly) > 0 && !c.Auth.Enabled {
		bad("server.login_only: needs auth.enabled: true")
	}
	if c.Docker.Live && c.Docker.Proxy != "" {
		bad("docker: live and proxy are two ways to count; use one")
	}
	if len(c.Server.Disks) == 0 {
		c.Server.Disks = []Disk{{Label: "disk", Path: "/"}}
	}
	for i, d := range c.Server.Disks {
		if d.Path == "" {
			bad("server.disks[%d]: path is required", i)
		}
		if d.Label == "" {
			c.Server.Disks[i].Label = "disk"
		}
	}
	if slices.Contains(c.Server.Show, "containers") && !c.Docker.Enabled {
		bad("server.show: \"containers\" needs docker.enabled: true")
	}

	if c.Auth.Enabled {
		if c.Auth.PasswordHash == "" {
			bad("auth.password_hash: required when auth is enabled (run: bezel hash-password)")
		} else if !strings.HasPrefix(c.Auth.PasswordHash, "pbkdf2-sha256$") {
			bad("auth.password_hash: not a Bezel hash (run: bezel hash-password)")
		}
		if c.Auth.SessionDays < 1 {
			bad("auth.session_days: must be 1 or more")
		}
		if c.Auth.Secret != "" && len(c.Auth.Secret) < 32 {
			bad("auth.secret: use at least 32 characters")
		}
	}

	c.validateApps(bad)

	if len(c.Groups) == 0 {
		bad("groups: add at least one group of links")
	}
	labels := map[string]bool{strings.ToLower(c.Server.Name): true}
	for gi, g := range c.Groups {
		for li, l := range g.Links {
			at := fmt.Sprintf("groups[%d].links[%d]", gi, li)
			if l.Label == "" {
				bad("%s: label is required", at)
			}
			if labels[strings.ToLower(l.Label)] {
				bad("%s: label %q is used twice", at, l.Label)
			}
			labels[strings.ToLower(l.Label)] = true
			if l.URL == "" {
				bad("%s: url is required", at)
			} else if u, err := url.Parse(l.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "mailto") {
				bad("%s: url must start with https://, http:// or mailto:", at)
			}
			if l.Name == "" {
				c.Groups[gi].Links[li].Name = l.Label
			}
			switch l.Check {
			case "":
				if strings.HasPrefix(l.URL, "http") {
					c.Groups[gi].Links[li].Check = "browser"
				} else {
					c.Groups[gi].Links[li].Check = "none"
				}
			case "browser", "none":
			default:
				bad("%s: check must be browser or none", at)
			}
			if l.Probe != "" && l.Live != "" {
				bad("%s: probe and live are two ways to check; use one", at)
			}
			if l.Probe != "" {
				if u, err := url.Parse(l.Probe); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
					bad("%s: probe must be an http:// or https:// address", at)
				}
			}
		}
	}

	for i, p := range c.Plugins {
		if p.Type == "" {
			bad("plugins[%d]: type is required", i)
		}
		if p.Slot != "" && p.Slot != "row" && p.Slot != "footer" {
			bad("plugins[%d]: slot must be row or footer", i)
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("%d problem(s):\n  - %s", len(errs), strings.Join(errs, "\n  - "))
	}
	return nil
}

// validateApps checks the settings of the apps side: who may see the map, the files, the names.
func (c *Config) validateApps(bad func(string, ...any)) {
	switch c.Auth.Protect {
	case "page":
	case "map":
		if !c.Auth.Enabled {
			bad("auth.protect: map needs auth.enabled: true")
		}
		if !c.HasMap() {
			bad("auth.protect: map needs data and apps with uses; without them the whole page would be open")
		}
	default:
		bad("auth.protect: must be page or map")
	}
	if c.HasMap() && !c.Auth.Enabled {
		bad("data and apps.uses show how your server works inside: they need auth.enabled: true")
	}
	if c.AppsLive == "" && c.NeedsLive() {
		bad("docker.live and a link's live read the file of apps_live: set it")
	}
	// for a count, a link or the live plugin the file is enough; beside the apps it needs a login
	used := c.NeedsLive() || slices.ContainsFunc(c.Plugins, func(p PluginConfig) bool { return p.On() && p.Type == "live" })
	if c.AppsLive != "" && !c.Auth.Enabled && (len(c.Apps) > 0 || !used) {
		bad("apps_live shows what runs in which version: it needs auth.enabled: true")
	}
	if c.AppsLive != "" && len(c.Apps) == 0 && !used {
		bad("apps_live: needs apps to show it with, or docker.live, a link's live or the plugin live")
	}

	ids := map[string]bool{}
	for gi, g := range c.Data {
		for ii, it := range g.Items {
			at := fmt.Sprintf("data[%d].items[%d]", gi, ii)
			if it.ID == "" {
				bad("%s: id is required", at)
			} else if ids[it.ID] {
				bad("%s: id %q is used twice", at, it.ID)
			}
			ids[it.ID] = true
			if it.Name == "" {
				c.Data[gi].Items[ii].Name = it.ID
			}
		}
	}
	names := map[string]bool{}
	for ai, a := range c.Apps {
		at := fmt.Sprintf("apps[%d]", ai)
		if a.Name == "" {
			bad("%s: name is required", at)
		} else if names[strings.ToLower(a.Name)] {
			bad("%s: name %q is used twice", at, a.Name)
		}
		names[strings.ToLower(a.Name)] = true
		if a.Source != "" {
			if u, err := url.Parse(a.Source); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
				bad("%s: source must start with https:// or http://", at)
			}
		}
		used := map[string]bool{}
		for ui, u := range a.Uses {
			if !ids[u.Data] {
				bad("%s.uses[%d]: data %q is not in data", at, ui, u.Data)
			}
			if used[u.Data] {
				bad("%s.uses[%d]: data %q is used twice", at, ui, u.Data)
			}
			used[u.Data] = true
			if u.How != "reads" && u.How != "writes" && u.How != "both" {
				bad("%s.uses[%d]: how must be reads, writes or both", at, ui)
			}
		}
	}
}

// IsLAN reports whether a request host matches lan.hosts ("*.nimory" style).
func (c *Config) IsLAN(host string) bool {
	host = strings.ToLower(host)
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h
	}
	for _, p := range c.LAN.Hosts {
		p = strings.ToLower(p)
		if p == host || (strings.HasPrefix(p, "*.") && strings.HasSuffix(host, p[1:])) {
			return true
		}
	}
	return false
}
