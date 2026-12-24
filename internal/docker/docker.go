// Package docker counts containers through the Docker API (read-only).
package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	http *http.Client
	base string
}

// New talks to a unix socket, or to an HTTP proxy such as docker-socket-proxy.
func New(socket, proxy string) *Client {
	if proxy != "" {
		return &Client{http: &http.Client{Timeout: 5 * time.Second}, base: strings.TrimSuffix(proxy, "/")}
	}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}
	return &Client{http: &http.Client{Transport: tr, Timeout: 5 * time.Second}, base: "http://docker"}
}

// Count returns how many containers are running (healthy or not) out of all.
func (c *Client) Count(ctx context.Context) (running, total int, err error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/containers/json?all=1", nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, fmt.Errorf("docker: %s", resp.Status)
	}
	var list []struct{ State string }
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return 0, 0, err
	}
	for _, x := range list {
		if x.State == "running" {
			running++
		}
	}
	return running, len(list), nil
}
