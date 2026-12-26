// Package live reads the file behind apps_live: what is up on the server, how
// many containers run, and when the last backup was. Another program writes
// it, so Bezel needs no Docker access, and trusts nothing in it: a value that
// does not fit is left out. The format is in the README.
package live

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	MaxAge  = 5 * time.Minute // older than this: nobody knows
	maxSize = 256 << 10
	maxDate = 1 << 40 // seconds; keeps time arithmetic far from overflowing
)

// The states of an app. Unknown is never in the file: it is what an old file
// or a strange value turns into.
const (
	Up       = "up"
	Starting = "starting"
	Sick     = "sick"
	Down     = "down"
	Unknown  = "unknown"
)

var (
	version = regexp.MustCompile(`^[0-9][A-Za-z0-9.+-]{0,39}$`)
	places  = map[string]string{"gitlab": "GitLab", "github": "GitHub", "codeberg": "Codeberg"}
	states  = []string{Up, Starting, Sick, Down}
)

// App is one app in the file. State is empty for an app that has nothing
// running here (a phone app).
type App struct {
	State   string `json:"state,omitempty"`
	Version string `json:"version,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Links   []Link `json:"links,omitempty"`
}

type Link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Count is how many containers run, of how many.
type Count struct{ Running, Total int }

// File is what the file says. One that is too old keeps versions and links,
// but no state and no count.
type File struct {
	Apps       map[string]App
	Containers *Count    // nil: not known
	Backup     time.Time // zero: not known
	Old        bool
}

// State of one app: Unknown when the file does not know it.
func (f File) State(app string) string {
	if a, ok := f.Apps[Key(app)]; ok && a.State != "" {
		return a.State
	}
	return Unknown
}

// Key is how an app's name in config.yml is spelled in the file.
func Key(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "-")
}

// Read reads the file. An error never names its path.
func Read(path string, now time.Time) (File, error) {
	f, err := os.Open(path)
	if err != nil {
		return File{}, errors.New("the file of apps_live can't be opened")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return File{}, errors.New("the file of apps_live can't be read")
	}
	if len(b) > maxSize {
		return File{}, errors.New("the file of apps_live is too big")
	}
	var in struct {
		V          int    `json:"v"`
		Time       int64  `json:"time"`
		Containers *Count `json:"containers"`
		Backup     int64  `json:"backup"`
		Apps       []struct {
			Name, State, Version, Phone string
			Links                       []struct{ Place, URL string }
		} `json:"apps"`
	}
	if json.Unmarshal(b, &in) != nil || in.V != 1 {
		return File{}, errors.New("the file of apps_live is not in the format that Bezel knows")
	}
	age := now.Sub(time.Unix(min(max(in.Time, 0), maxDate), 0))
	out := File{Apps: map[string]App{}, Old: age > MaxAge || age < -MaxAge}
	if c := in.Containers; c != nil && !out.Old && c.Running >= 0 && c.Running <= c.Total {
		out.Containers = c
	}
	if in.Backup > 0 && in.Backup < maxDate {
		if t := time.Unix(in.Backup, 0); t.Before(now.Add(MaxAge)) {
			out.Backup = t
		}
	}
	for _, a := range in.Apps {
		var l App
		if a.State != "" {
			l.State = Unknown
			if !out.Old && slices.Contains(states, a.State) {
				l.State = a.State
			}
		}
		if version.MatchString(a.Version) {
			l.Version = a.Version
		}
		if version.MatchString(a.Phone) {
			l.Phone = a.Phone
		}
		for _, k := range a.Links {
			u, err := url.Parse(k.URL)
			if name := places[k.Place]; name != "" && err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil {
				l.Links = append(l.Links, Link{name, u.String()})
			}
		}
		out.Apps[Key(a.Name)] = l
	}
	return out, nil
}
