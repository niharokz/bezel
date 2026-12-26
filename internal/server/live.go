package server

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The file behind apps_live says what is up now. Another program writes it,
// so Bezel trusts nothing in it: a value that does not fit is left out.
const (
	liveMaxAge  = 5 * time.Minute // older than this: nobody knows
	liveMaxSize = 256 << 10
)

var (
	liveVersion = regexp.MustCompile(`^[0-9][A-Za-z0-9.+-]{0,39}$`)
	livePlaces  = map[string]string{"gitlab": "GitLab", "github": "GitHub", "codeberg": "Codeberg"}
	liveStates  = []string{"up", "starting", "sick", "down"}
)

// live is one app as its member sees it. State is one of liveStates, unknown,
// or empty for an app that has nothing running here (a phone app).
type live struct {
	State   string     `json:"state,omitempty"`
	Version string     `json:"version,omitempty"`
	Phone   string     `json:"phone,omitempty"`
	Links   []liveLink `json:"links,omitempty"`
}

type liveLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// liveKey is how an app's name in config.yml is spelled in the file.
func liveKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "-")
}

// readLive reads the file. ok is false when there is none that can be read;
// a file that is too old keeps its versions and links, but no state.
func readLive(path string, now time.Time) (apps map[string]live, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, liveMaxSize+1))
	if err != nil || len(b) > liveMaxSize {
		return nil, false
	}
	var in struct {
		V    int   `json:"v"`
		Time int64 `json:"time"`
		Apps []struct {
			Name, State, Version, Phone string
			Links                       []struct{ Place, URL string }
		} `json:"apps"`
	}
	if json.Unmarshal(b, &in) != nil || in.V != 1 {
		return nil, false
	}
	age := now.Sub(time.Unix(in.Time, 0))
	old := age > liveMaxAge || age < -liveMaxAge
	apps = map[string]live{}
	for _, a := range in.Apps {
		var l live
		if a.State != "" {
			l.State = "unknown"
			if !old && slices.Contains(liveStates, a.State) {
				l.State = a.State
			}
		}
		if liveVersion.MatchString(a.Version) {
			l.Version = a.Version
		}
		if liveVersion.MatchString(a.Phone) {
			l.Phone = a.Phone
		}
		for _, k := range a.Links {
			u, err := url.Parse(k.URL)
			if name := livePlaces[k.Place]; name != "" && err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil {
				l.Links = append(l.Links, liveLink{name, u.String()})
			}
		}
		apps[liveKey(a.Name)] = l
	}
	return apps, true
}

// addLive puts what the file says beside each app. Only for a member.
func (s *Server) addLive(apps []app) {
	known, ok := readLive(s.cfg.AppsLive, time.Now())
	for i := range apps {
		if l, found := known[liveKey(apps[i].Name)]; found {
			apps[i].Live = &l
		} else if !ok {
			apps[i].Live = &live{State: "unknown"}
		}
	}
}
