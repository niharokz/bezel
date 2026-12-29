package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"gitlab.com/niharokz/bezel/internal/checks"
	"gitlab.com/niharokz/bezel/internal/config"
	"gitlab.com/niharokz/bezel/internal/docker"
	"gitlab.com/niharokz/bezel/internal/live"
	"gitlab.com/niharokz/bezel/internal/plugin"
	"gitlab.com/niharokz/bezel/internal/system"
)

// snapshot is everything collected in one refresh.
type snapshot struct {
	sys            system.Snapshot
	running, total int
	dockerOK       bool
	probes         map[string]string // probe URL → up | down
	live           live.File         // what apps_live says, when a count or a link needs it
	rows, footer   []plugin.Reading
	at             time.Time
}

type loaded struct {
	cfg  config.PluginConfig
	p    plugin.Plugin
	slot string
}

type collector struct {
	cfg     *config.Config
	sys     *system.Collector
	dock    *docker.Client
	plugins []loaded

	mu   sync.RWMutex
	last snapshot
}

func newCollector(cfg *config.Config) (*collector, error) {
	c := &collector{cfg: cfg, sys: system.New(cfg.Server)}
	if cfg.Docker.Enabled && !cfg.Docker.Live {
		c.dock = docker.New(cfg.Docker.Socket, cfg.Docker.Proxy)
	}
	httpc := &http.Client{Timeout: 5 * time.Second}
	for i, pc := range cfg.Plugins {
		if !pc.On() {
			continue
		}
		p, err := plugin.New(pc.Type, plugin.Options(pc.Options), plugin.Env{Location: cfg.Location, HTTP: httpc, Label: pc.Label, Live: cfg.AppsLive})
		if err != nil {
			return nil, fmt.Errorf("plugins[%d] (%s): %w", i, pc.Type, err)
		}
		slot := pc.Slot
		if slot == "" {
			slot = "row"
			if s, ok := p.(plugin.Slotter); ok {
				slot = s.DefaultSlot()
			}
		}
		c.plugins = append(c.plugins, loaded{pc, p, slot})
	}
	return c, nil
}

func (c *collector) get() snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.last
}

// run collects once now, then every refresh interval until ctx ends.
func (c *collector) run(ctx context.Context) {
	c.collect(ctx)
	t := time.NewTicker(c.cfg.Refresh.Duration)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.collect(ctx)
		}
	}
}

// collect asks every source at the same time and keeps one new snapshot for the page.
func (c *collector) collect(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, min(c.cfg.Refresh.Duration-time.Second, 15*time.Second))
	defer cancel()

	var s snapshot
	var wg sync.WaitGroup

	if c.dock != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, t, err := c.dock.Count(ctx)
			if err != nil {
				log.Printf("docker: %v", err)
				return
			}
			s.running, s.total, s.dockerOK = r, t, true
		}()
	}

	if c.cfg.NeedsLive() {
		f, err := live.Read(c.cfg.AppsLive, time.Now())
		if err != nil {
			log.Printf("apps_live: %v", err)
		}
		s.live = f
		if n := f.Containers; n != nil && c.cfg.Docker.Enabled && c.cfg.Docker.Live {
			s.running, s.total, s.dockerOK = n.Running, n.Total, true
		}
	}

	var urls []string
	seen := map[string]bool{}
	for _, g := range c.cfg.Groups {
		for _, l := range g.Links {
			if l.Probe != "" && !seen[l.Probe] {
				seen[l.Probe] = true
				urls = append(urls, l.Probe)
			}
		}
	}
	wg.Add(1)
	go func() { defer wg.Done(); s.probes = checks.Run(ctx, urls) }()

	results := make([][]plugin.Reading, len(c.plugins))
	for i, lp := range c.plugins {
		wg.Add(1)
		go func(i int, lp loaded) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("plugin %s panicked: %v", lp.cfg.Type, r)
					results[i] = []plugin.Reading{{Label: label(lp), Value: "N/A", State: plugin.Warn}}
				}
			}()
			rs, err := lp.p.Collect(ctx)
			if err != nil {
				log.Printf("plugin %s: %v", lp.cfg.Type, err)
				rs = []plugin.Reading{{Label: label(lp), Value: "N/A", State: plugin.Warn}}
			}
			results[i] = rs
		}(i, lp)
	}
	wg.Wait()

	for i, lp := range c.plugins {
		if lp.slot == "footer" {
			s.footer = append(s.footer, results[i]...)
		} else {
			s.rows = append(s.rows, results[i]...)
		}
	}

	containers := ""
	if s.dockerOK {
		containers = fmt.Sprintf("%d / %d", s.running, s.total)
	}
	s.sys = c.sys.Collect(containers)
	s.at = time.Now()

	c.mu.Lock()
	c.last = s
	c.mu.Unlock()
}

func label(lp loaded) string {
	if lp.cfg.Label != "" {
		return lp.cfg.Label
	}
	return lp.cfg.Type
}
