package live

import (
	"strings"
	"testing"

	"gitlab.com/niharokz/bezel/internal/plugin"
)

func TestMistakes(t *testing.T) {
	for want, o := range map[string]plugin.Options{
		"must be backup or app": {},
		"needs app":             {"show": "app"},
		"only with show: app":   {"show": "backup", "app": "pad"},
		"warn_after":            {"show": "backup", "warn_after": "soon"},
	} {
		if _, err := New(o, plugin.Env{Live: "x"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if _, err := New(plugin.Options{"show": "backup"}, plugin.Env{}); err == nil {
		t.Error("it starts without a file")
	}
}
