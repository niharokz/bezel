// Package ollama shows which local model is loaded, or "idle".
package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gitlab.com/niharokz/bezel/internal/plugin"
)

func init() { plugin.Register("ollama", New) }

type Ollama struct {
	url, label string
	http       *http.Client
}

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
	p := &Ollama{url: strings.TrimSuffix(o.String("url", "http://ollama:11434"), "/"), label: env.Label, http: env.HTTP}
	if p.label == "" {
		p.label = "llm"
	}
	return p, nil
}

func (p *Ollama) Collect(ctx context.Context) ([]plugin.Reading, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, p.url+"/api/ps", nil)
	resp, err := p.http.Do(req)
	if err != nil {
		return []plugin.Reading{{Label: p.label, Value: "offline", State: plugin.Bad}}, nil
	}
	defer resp.Body.Close()
	var ps struct {
		Models []struct{ Name string } `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ps); err != nil {
		return nil, fmt.Errorf("ollama: %w", err)
	}
	if len(ps.Models) == 0 {
		return []plugin.Reading{{Label: p.label, Value: "idle"}}, nil
	}
	return []plugin.Reading{{Label: p.label, Value: ps.Models[0].Name, State: plugin.OK}}, nil
}
