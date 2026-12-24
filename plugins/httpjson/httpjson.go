// Package httpjson reads a value from a JSON (or plain text) URL.
//
//   - type: http
//     label: printer
//     url: http://octoprint:5000/api/job
//     path: progress.completion   # dot path into the JSON; omit for plain text
//     format: "{}%"               # optional; {} is replaced by the value
package httpjson

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"gitlab.com/niharokz/bezel/internal/plugin"
)

func init() { plugin.Register("http", New) }

type HTTP struct {
	url, path, format, label string
	headers                  map[string]string
	http                     *http.Client
	opts                     plugin.Options
}

func New(o plugin.Options, env plugin.Env) (plugin.Plugin, error) {
	if err := o.Require("url"); err != nil {
		return nil, err
	}
	h := &HTTP{url: o.String("url", ""), path: o.String("path", ""), format: o.String("format", "{}"), label: env.Label, http: env.HTTP, opts: o, headers: map[string]string{}}
	if h.label == "" {
		return nil, fmt.Errorf("label is required")
	}
	if m, ok := o["headers"].(map[string]any); ok {
		for k, v := range m {
			h.headers[k] = fmt.Sprint(v)
		}
	}
	return h, nil
}

func (h *HTTP) Collect(ctx context.Context) ([]plugin.Reading, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.url, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range h.headers {
		req.Header.Set(k, v)
	}
	resp, err := h.http.Do(req)
	if err != nil {
		return []plugin.Reading{{Label: h.label, Value: "offline", State: plugin.Bad}}, nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return []plugin.Reading{{Label: h.label, Value: resp.Status, State: plugin.Bad}}, nil
	}
	v := strings.TrimSpace(string(body))
	if h.path != "" {
		var doc any
		if err := json.Unmarshal(body, &doc); err != nil {
			return nil, fmt.Errorf("not JSON: %w", err)
		}
		x, ok := dig(doc, h.path)
		if !ok {
			return nil, fmt.Errorf("path %q not found", h.path)
		}
		v = str(x)
	}
	v = strings.ReplaceAll(h.format, "{}", v)
	return []plugin.Reading{{Label: h.label, Value: v, State: plugin.StateFor(v, h.opts)}}, nil
}

func dig(doc any, path string) (any, bool) {
	for _, part := range strings.Split(path, ".") {
		switch d := doc.(type) {
		case map[string]any:
			v, ok := d[part]
			if !ok {
				return nil, false
			}
			doc = v
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(d) {
				return nil, false
			}
			doc = d[i]
		default:
			return nil, false
		}
	}
	return doc, true
}

func str(x any) string {
	switch v := x.(type) {
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		return v
	case nil:
		return "N/A"
	}
	b, _ := json.Marshal(x)
	return string(b)
}
