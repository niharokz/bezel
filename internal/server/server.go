// Package server serves the dial, its API, the login page and the files
// that make Bezel installable as a phone app.
package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"gitlab.com/niharokz/bezel/internal/auth"
	"gitlab.com/niharokz/bezel/internal/config"
	"gitlab.com/niharokz/bezel/web"
)

type Server struct {
	cfg      *config.Config
	col      *collector
	auth     *auth.Auth
	tmpl     *template.Template
	static   fs.FS
	icons    *iconSet
	version  string
	assetVer string
	js       map[string][]byte // scripts with versioned import paths
}

func New(cfg *config.Config, version string) (*Server, error) {
	col, err := newCollector(cfg)
	if err != nil {
		return nil, err
	}
	static, _ := fs.Sub(web.FS, "static")
	tmpl, err := template.ParseFS(web.FS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, col: col, tmpl: tmpl, static: static, version: version}
	if s.icons, err = buildIcons(cfg, static, s.appColor()); err != nil {
		return nil, err
	}
	s.assetVer = assetVersion(static, version, s.icons.logo)
	s.js = versionImports(static, s.assetVer)
	if cfg.Auth.Enabled {
		s.auth = auth.New(cfg.Auth.PasswordHash, cfg.Auth.Secret, cfg.Auth.SessionDays, cfg.Auth.TrustProxy)
	}
	return s, nil
}

// Run starts collecting and serves until ctx ends.
func (s *Server) Run(ctx context.Context) error {
	go s.col.run(ctx)
	srv := &http.Server{
		Addr:              s.cfg.Listen,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	}()
	log.Printf("bezel %s listening on %s", s.version, s.cfg.Listen)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /api/status", s.api)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.loginPost)
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("GET /manifest.webmanifest", s.manifest)
	mux.HandleFunc("GET /sw.js", s.serviceWorker)
	mux.HandleFunc("GET /favicon.svg", s.favicon)
	mux.HandleFunc("GET /favicon.ico", s.favicon)
	mux.HandleFunc("GET /logo", s.logo)
	mux.HandleFunc("GET /icons/{name}", s.icon)
	mux.Handle("GET /static/", http.StripPrefix("/static/", s.staticFiles()))
	mux.HandleFunc("/", s.notFound)
	return s.headers(s.gate(mux))
}

// gate sends visitors to /login when auth is on. Assets needed to draw the
// login page and to install the app stay public; data never does.
func (s *Server) gate(next http.Handler) http.Handler {
	if s.auth == nil || s.cfg.Auth.Protect == "map" { // then status() leaves the map out
		return next
	}
	open := func(p string) bool {
		return p == "/login" || p == "/healthz" || p == "/manifest.webmanifest" || p == "/sw.js" ||
			p == "/favicon.svg" || p == "/favicon.ico" || p == "/logo" ||
			strings.HasPrefix(p, "/static/") || strings.HasPrefix(p, "/icons/")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if open(r.URL.Path) || s.auth.Valid(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"login required"}`))
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

func (s *Server) headers(next http.Handler) http.Handler {
	fonts := ""
	if s.cfg.UI.GoogleFonts {
		fonts = " https://fonts.googleapis.com"
	}
	fontSrc := "'self'"
	if s.cfg.UI.GoogleFonts {
		fontSrc += " https://fonts.gstatic.com"
	}
	csp := strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'" + fonts,
		"font-src " + fontSrc,
		"img-src 'self' data: https:",
		"connect-src 'self' https: http:", // the browser checks your links directly
		"manifest-src 'self'",
		"worker-src 'self'",
		"frame-ancestors 'none'",
		"base-uri 'none'",
		"form-action 'self'",
	}, "; ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

type pageData struct {
	Title, Data, V, Theme string
	GoogleFonts           bool
	Lock, Unlock          bool // which of the two buttons the top bar has
	Apps                  bool
	Error                 string
	Logo                  logoInfo
}

func (s *Server) render(w http.ResponseWriter, name string, d pageData) {
	d.V, d.GoogleFonts, d.Title = s.assetVer, s.cfg.UI.GoogleFonts, s.cfg.Title
	t, _ := json.Marshal(s.status(false, false).Theme)
	d.Theme = string(t)
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, d); err != nil {
		log.Printf("template %s: %v", name, err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Write(buf.Bytes())
}

// member reports whether this visitor has logged in.
func (s *Server) member(r *http.Request) bool { return s.auth != nil && s.auth.Valid(r) }

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	in := s.member(r)
	st := s.status(s.cfg.IsLAN(r.Host), in)
	b, _ := json.Marshal(st)
	s.render(w, "index.html", pageData{Data: string(b), Lock: in, Unlock: s.auth != nil && !in, Apps: len(st.Apps) > 0, Logo: st.Logo})
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(s.status(s.cfg.IsLAN(r.Host), s.member(r)))
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if s.auth == nil || s.auth.Valid(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, "login.html", pageData{Logo: s.status(false, false).Logo})
}

func (s *Server) loginPost(w http.ResponseWriter, r *http.Request) {
	if s.auth == nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if !auth.SameOrigin(r) {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return
	}
	if msg := s.auth.Login(w, r); msg != "" {
		w.WriteHeader(http.StatusUnauthorized)
		s.render(w, "login.html", pageData{Error: msg, Logo: s.status(false, false).Logo})
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if s.auth != nil && auth.SameOrigin(r) {
		s.auth.Logout(w, r)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	if s.cfg.NotFoundURL != "" {
		http.Redirect(w, r, s.cfg.NotFoundURL, http.StatusFound)
		return
	}
	http.Error(w, "not found", http.StatusNotFound)
}

// staticFiles serves embedded assets. Versioned URLs (?v=) are cached for a
// year; directory listings are never shown.
func (s *Server) staticFiles() http.Handler {
	fsrv := http.FileServerFS(s.static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if info, err := fs.Stat(s.static, name); err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if b, ok := s.js[name]; ok {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(b)
			return
		}
		fsrv.ServeHTTP(w, r)
	})
}

// versionImports rewrites `from "./x.js"` to `from "./x.js?v=…"` in the
// embedded scripts, so an upgrade never mixes old and new modules.
func versionImports(static fs.FS, v string) map[string][]byte {
	out := map[string][]byte{}
	_ = fs.WalkDir(static, "js", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".js") {
			return nil
		}
		b, _ := fs.ReadFile(static, p)
		out[p] = importRE.ReplaceAll(b, []byte(`from "./$1.js?v=`+v+`"`))
		return nil
	})
	return out
}

var importRE = regexp.MustCompile(`from "\./([a-z0-9_-]+)\.js"`)

// assetVersion changes whenever any embedded file, the logo file or the version
// changes, so browsers and the service worker pick up new files at once.
func assetVersion(static fs.FS, version string, logo []byte) string {
	h := sha256.New()
	h.Write([]byte(version))
	h.Write(logo)
	_ = fs.WalkDir(static, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := fs.ReadFile(static, p)
			h.Write([]byte(p))
			h.Write(b)
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:10]
}
