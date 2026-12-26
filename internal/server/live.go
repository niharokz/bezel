package server

import (
	"time"

	"gitlab.com/niharokz/bezel/internal/live"
)

// addLive puts what the file behind apps_live says beside each app. Only for
// a member.
func (s *Server) addLive(apps []app) {
	f, err := live.Read(s.cfg.AppsLive, time.Now())
	for i := range apps {
		if l, found := f.Apps[live.Key(apps[i].Name)]; found {
			apps[i].Live = &l
		} else if err != nil {
			apps[i].Live = &live.App{State: live.Unknown}
		}
	}
}

// linkState is a link's `live` app as the server's own check of it. An app
// that starts or is sick may still answer, so that says nothing.
func linkState(state string) string {
	if state == live.Up || state == live.Down {
		return state
	}
	return ""
}
