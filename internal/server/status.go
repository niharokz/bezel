package server

import (
	"slices"
	"time"

	"gitlab.com/niharokz/bezel/internal/live"
)

// Status is the only shape that leaves the server — rendered into the page
// and served at /api/status. It holds what config.yml chose to show and
// nothing else: no container names, ports or file paths.
type Status struct {
	Title   string     `json:"title"`
	Version string     `json:"version"`
	Server  serverInfo `json:"server"`
	Logo    logoInfo   `json:"logo"`
	Lines   []line     `json:"lines"`
	Rows    []row      `json:"rows"`
	Rings   []ring     `json:"rings"`
	Docker  *dockerSum `json:"docker,omitempty"`
	Groups  []group    `json:"groups"`
	Footer  string     `json:"footer"`
	Updated string     `json:"updated"`
	Refresh int        `json:"refresh"` // seconds
	Auth    bool       `json:"auth"`
	Theme   themeInfo  `json:"theme"`
	UI      uiInfo     `json:"ui"`
	Apps    []app      `json:"apps,omitempty"`
	Map     *appMap    `json:"map,omitempty"` // only with a login
}

type app struct {
	Name   string    `json:"name"`
	Short  string    `json:"short"`
	What   string    `json:"what"`
	Source string    `json:"source,omitempty"`
	Live   *live.App `json:"live,omitempty"` // only with a login
}

// appMap is which app uses which data. Uses has one list per app, in order.
type appMap struct {
	Data []dataGroup `json:"data"`
	Uses [][]use     `json:"uses"`
}

type dataGroup struct {
	Title string     `json:"title"`
	Items []dataItem `json:"items"`
}

type dataItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type use struct {
	Data string `json:"data"`
	How  string `json:"how"`
	Note string `json:"note"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Tagline string `json:"tagline"`
}

type logoInfo struct {
	Emoji string `json:"emoji,omitempty"`
	Src   string `json:"src,omitempty"`
}

type line struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Short string `json:"short,omitempty"`
}

type row struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Ring  int    `json:"ring"`            // index into rings, or -1
	State string `json:"state,omitempty"` // plugin rows: ok | warn | bad
}

type ring struct {
	Key string `json:"key"`
	Pct int    `json:"pct"`
}

type dockerSum struct {
	Running int `json:"running"`
	Total   int `json:"total"`
}

type group struct {
	Title string `json:"title"`
	Links []link `json:"links"`
}

type link struct {
	Label  string `json:"label"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	What   string `json:"what"`
	Check  string `json:"check"`            // browser | none
	Server string `json:"server,omitempty"` // up | down, from the server's own probe or apps_live
}

type themeInfo struct {
	Default string `json:"default"`
	Dark    string `json:"dark"`
	Light   string `json:"light"`
}

type uiInfo struct {
	Hint     bool   `json:"hint"`
	Clock    string `json:"clock"`
	Timezone string `json:"timezone"`
	TZLabel  string `json:"tzLabel"`
}

// status builds what one visitor gets. member = with a login: only then the
// map is in it at all, so it can't be found in the page source either. The
// same goes for the readings in server.login_only.
func (s *Server) status(lan, member bool) Status {
	cfg := s.cfg
	snap := s.col.get()

	st := Status{
		Title:   cfg.Title,
		Version: s.version,
		Server:  serverInfo{cfg.Server.Name, cfg.Server.Tagline},
		Footer:  cfg.Footer.Text,
		Refresh: int(cfg.Refresh.Seconds()),
		Auth:    cfg.Auth.Enabled,
		Theme:   themeInfo{cfg.Theme.Default, cfg.Theme.Dark, cfg.Theme.Light},
		UI: uiInfo{
			Hint: cfg.UI.Hint, Clock: cfg.UI.DateFormat, Timezone: cfg.Timezone,
			TZLabel: time.Now().In(cfg.Location).Format("MST"),
		},
	}
	switch {
	case cfg.Logo.Image != "":
		st.Logo.Src = "/logo?v=" + s.assetVer
	case cfg.Logo.URL != "":
		st.Logo.Src = cfg.Logo.URL
	default:
		st.Logo.Emoji = cfg.Logo.Emoji
	}
	if !snap.at.IsZero() {
		st.Updated = snap.at.In(cfg.Location).Format("15:04")
	}

	for _, k := range cfg.Server.Rings {
		st.Rings = append(st.Rings, ring{Key: k, Pct: snap.sys.Pct[k]})
	}
	hidden := func(key string) bool { return !member && slices.Contains(cfg.Server.LoginOnly, key) }
	for _, l := range snap.sys.Lines {
		if hidden(l.Key) {
			continue
		}
		st.Lines = append(st.Lines, line(l))
	}
	diskSeen := false
	for _, r := range snap.sys.Rows {
		if hidden(r.Key) {
			continue
		}
		idx := slices.Index(cfg.Server.Rings, r.Key)
		if r.Key == "disk" {
			if diskSeen {
				idx = -1 // only the first disk has a ring
			}
			diskSeen = true
		}
		st.Rows = append(st.Rows, row{Label: r.Label, Value: r.Value, Ring: idx})
	}
	for _, r := range snap.rows {
		st.Rows = append(st.Rows, row{Label: r.Label, Value: r.Value, Ring: -1, State: r.State})
	}
	if len(snap.footer) > 0 {
		st.Footer = snap.footer[0].Value
	}
	if snap.dockerOK {
		st.Docker = &dockerSum{snap.running, snap.total}
	}

	for _, g := range cfg.Groups {
		out := group{Title: g.Title}
		for _, l := range g.Links {
			if l.LANOnly && !lan {
				continue
			}
			u := l.URL
			if lan && l.LANURL != "" {
				u = l.LANURL
			}
			up := snap.probes[l.Probe]
			if l.Live != "" {
				up = linkState(snap.live.State(l.Live))
			}
			out.Links = append(out.Links, link{
				Label: l.Label, Name: l.Name, URL: u, What: l.Description,
				Check: l.Check, Server: up,
			})
		}
		if len(out.Links) > 0 {
			st.Groups = append(st.Groups, out)
		}
	}
	for _, a := range cfg.Apps {
		st.Apps = append(st.Apps, app{Name: a.Name, Short: a.Short, What: a.Description, Source: a.Source})
	}
	if member && cfg.AppsLive != "" {
		s.addLive(st.Apps)
	}
	if member && cfg.HasMap() {
		m := &appMap{Data: []dataGroup{}, Uses: [][]use{}}
		for _, g := range cfg.Data {
			out := dataGroup{Title: g.Title, Items: []dataItem{}}
			for _, it := range g.Items {
				out.Items = append(out.Items, dataItem(it))
			}
			m.Data = append(m.Data, out)
		}
		for _, a := range cfg.Apps {
			us := []use{}
			for _, u := range a.Uses {
				us = append(us, use(u))
			}
			m.Uses = append(m.Uses, us)
		}
		st.Map = m
	}
	return st
}

// themeBG is used for the app manifest's colours.
var themeBG = map[string]string{
	"nimory": "#0b1716", "amoled": "#000000", "midnight": "#0a0f1f", "ember": "#17100c", "nord": "#2e3440",
	"paper": "#f6f5f1", "gold": "#fffdf7", "frost": "#eef3f8",
}

func (s *Server) appColor() string {
	t := s.cfg.Theme.Default
	if t == "auto" {
		t = s.cfg.Theme.Dark
	}
	if c, ok := themeBG[t]; ok {
		return c
	}
	return "#0b1716"
}
