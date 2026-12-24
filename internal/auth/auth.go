// Package auth puts the whole page behind a password when auth.enabled is on.
//
// Sessions are stateless: the cookie holds an expiry time and an HMAC of it,
// signed with auth.secret. Nothing is stored server-side, so the container
// can stay read-only. Without a configured secret a random one is made at
// start-up, which logs everyone out on restart.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const CookieName = "bezel_session"

type Auth struct {
	hash       string
	secret     []byte
	ttl        time.Duration
	trustProxy bool
	limiter    *limiter
}

func New(hash, secret string, days int, trustProxy bool) *Auth {
	key := []byte(secret)
	if len(key) == 0 {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
		log.Printf("auth: no auth.secret set; sessions will end when Bezel restarts")
	}
	return &Auth{hash: hash, secret: key, ttl: time.Duration(days) * 24 * time.Hour, trustProxy: trustProxy, limiter: newLimiter()}
}

func (a *Auth) sign(exp int64) string {
	b := make([]byte, 8, 8+sha256.Size)
	binary.BigEndian.PutUint64(b, uint64(exp))
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte("bezel-session-v1"))
	m.Write(b[:8])
	return base64.RawURLEncoding.EncodeToString(m.Sum(b))
}

// Valid reports whether the request carries a live session cookie.
func (a *Auth) Valid(r *http.Request) bool {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(raw) != 8+sha256.Size {
		return false
	}
	exp := int64(binary.BigEndian.Uint64(raw[:8]))
	if time.Now().Unix() > exp {
		return false
	}
	want, _ := base64.RawURLEncoding.DecodeString(a.sign(exp))
	return hmac.Equal(raw, want)
}

// Login checks the password and sets the cookie. It returns a message for
// the login page, or "" on success.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) string {
	ip := a.clientIP(r)
	if wait := a.limiter.blocked(ip); wait > 0 {
		return "Too many attempts. Try again in " + wait.Round(time.Minute).String() + "."
	}
	if !CheckPassword(a.hash, r.PostFormValue("password")) {
		a.limiter.fail(ip)
		time.Sleep(400 * time.Millisecond) // slow down guessing
		return "That password didn't work."
	}
	a.limiter.reset(ip)
	exp := time.Now().Add(a.ttl)
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: a.sign(exp.Unix()), Path: "/", Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
	return ""
}

func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)})
}

// SameOrigin blocks cross-site form posts (CSRF) using Origin/Referer.
func SameOrigin(r *http.Request) bool {
	src := r.Header.Get("Origin")
	if src == "" {
		src = r.Header.Get("Referer")
	}
	if src == "" {
		return true // old browsers / curl; the SameSite cookie still protects the session
	}
	u, err := url.Parse(src)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (a *Auth) clientIP(r *http.Request) string {
	if a.trustProxy {
		for _, h := range []string{"CF-Connecting-IP", "X-Real-IP"} {
			if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
				return v
			}
		}
		if v := r.Header.Get("X-Forwarded-For"); v != "" {
			first, _, _ := strings.Cut(v, ",")
			return strings.TrimSpace(first)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// limiter locks an address out for 15 minutes after 5 wrong passwords in 15 minutes.
type limiter struct {
	mu sync.Mutex
	m  map[string]*tries
}

type tries struct {
	n           int
	first, lock time.Time
}

const (
	maxTries = 5
	span     = 15 * time.Minute
)

func newLimiter() *limiter { return &limiter{m: map[string]*tries{}} }

func (l *limiter) blocked(ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.m[ip]
	if t == nil {
		return 0
	}
	if d := time.Until(t.lock); d > 0 {
		return d
	}
	return 0
}

func (l *limiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.m) > 10_000 { // don't let a flood grow memory forever
		for k, t := range l.m {
			if now.Sub(t.first) > span && now.After(t.lock) {
				delete(l.m, k)
			}
		}
	}
	t := l.m[ip]
	if t == nil || now.Sub(t.first) > span {
		t = &tries{first: now}
		l.m[ip] = t
	}
	t.n++
	if t.n >= maxTries {
		t.lock = now.Add(span)
		t.n, t.first = 0, now
	}
}

func (l *limiter) reset(ip string) {
	l.mu.Lock()
	delete(l.m, ip)
	l.mu.Unlock()
}
