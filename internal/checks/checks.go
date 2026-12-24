// Package checks probes links from inside the server's network.
//
// Any HTTP answer below 500 counts as up — a redirect to a login page still
// proves the app is alive. Redirects are not followed.
package checks

import (
	"context"
	"net/http"
	"sync"
	"time"
)

var client = &http.Client{
	Timeout:       4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Run probes every URL concurrently and returns url → "up" | "down".
func Run(ctx context.Context, urls []string) map[string]string {
	out := make(map[string]string, len(urls))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, u := range urls {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			state := "down"
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			if err == nil {
				req.Header.Set("User-Agent", "bezel-check")
				if resp, err := client.Do(req); err == nil {
					resp.Body.Close()
					if resp.StatusCode < 500 {
						state = "up"
					}
				}
			}
			mu.Lock()
			out[u] = state
			mu.Unlock()
		}(u)
	}
	wg.Wait()
	return out
}
