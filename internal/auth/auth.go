// Package auth puts the whole page behind a password when auth.enabled is on.
//
// Sessions are stateless: the cookie holds an expiry time and an HMAC of it,
// signed with a key made from auth.secret and the password hash, so a new
// password ends every session. Nothing is stored server-side, so the container
// can stay read-only. Without a configured secret a random one is made at
// start-up, which logs everyone out on restart.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"net/netip"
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
	one        chan struct{} // holds one: passwords are checked one after the other
}

func New(hash, secret string, days int, trustProxy bool) *Auth {
	key := []byte(secret)
	if len(key) == 0 {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
		log.Printf("auth: no auth.secret set; sessions will end when Bezel restarts")
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte("bezel-session-key-v2"))
	m.Write([]byte(hash))
	return &Auth{hash: hash, secret: m.Sum(nil), one: make(chan struct{}, 1), ttl: time.Duration(days) * 24 * time.Hour, trustProxy: trustProxy, limiter: newLimiter()}
}

func (a *Auth) sign(exp int64) string {
	b := make([]byte, 8, 8+sha256.Size)
	binary.BigEndian.PutUint64(b, uint64(exp))
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte("bezel-session-v2"))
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
	who := group(a.clientIP(r))
	pw := r.PostFormValue("password") // read before waiting for a turn
	if wait := a.limiter.blocked(who); wait > 0 {
		return tooMany(wait)
	}
	ok, wait, busy := a.check(r, who, pw)
	switch {
	case busy:
		return "Too many people are logging in right now. Try again in a moment."
	case wait > 0:
		return tooMany(wait)
	case !ok:
		time.Sleep(400 * time.Millisecond) // slow down guessing
		return "That password didn't work."
	}
	exp := time.Now().Add(a.ttl)
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: a.sign(exp.Unix()), Path: "/", Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
	return ""
}

func tooMany(wait time.Duration) string {
	return fmt.Sprintf("Too many attempts. Try again in %d min.", int(math.Ceil(wait.Minutes())))
}

// check tries one password. One check takes a good part of a second of a CPU,
// so only one runs at a time, and it counts as wrong before it starts: many
// requests at once get no more tries than one after the other.
func (a *Auth) check(r *http.Request, who, pw string) (ok bool, wait time.Duration, busy bool) {
	t := time.NewTimer(maxQueue)
	defer t.Stop()
	select {
	case a.one <- struct{}{}:
	case <-t.C:
		return false, 0, true
	case <-r.Context().Done():
		return false, 0, true
	}
	defer func() { <-a.one }()
	wait, slow := a.limiter.take(who)
	if wait > 0 {
		return false, wait, false
	}
	if ok = CheckPassword(a.hash, pw); ok {
		a.limiter.reset(who)
	} else if slow {
		time.Sleep(crowdWait) // the next one waits too
	}
	return ok, 0, false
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
			if v := strings.TrimSpace(r.Header.Get(h)); isIP(v) {
				return v
			}
		}
		// the last entry is the proxy's own, the ones before it are what the client wrote
		all := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last := strings.TrimSpace(all[len(all)-1]); isIP(last) {
			return last
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isIP(s string) bool { _, err := netip.ParseAddr(s); return err == nil }

// group is who shares one limit: an IPv4 address, or a whole IPv6 network
// (/64), because a single home or server has all addresses of one.
func group(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if a = a.Unmap().WithZone(""); a.Is4() {
		return a.String()
	}
	p, _ := a.Prefix(64)
	return p.String()
}

// limiter locks an address out for 15 minutes after 5 wrong passwords in 15
// minutes. When many addresses guess together, every check gets slower; nobody
// is locked out for what others do.
type limiter struct {
	mu  sync.Mutex
	m   map[string]*tries
	all tries // wrong passwords from everybody
}

type tries struct {
	n           int
	first, lock time.Time
}

const (
	maxTries = 5
	span     = 15 * time.Minute

	crowd     = 30              // wrong passwords from everybody in span, then
	crowdWait = 2 * time.Second // each check takes this much longer
	maxQueue  = 10 * time.Second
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

// take counts a try as wrong before it is made; reset takes that back. wait
// is above 0 when there is no try left, slow is true when a crowd is guessing.
func (l *limiter) take(ip string) (wait time.Duration, slow bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if t := l.m[ip]; t != nil && t.lock.After(now) {
		return t.lock.Sub(now), false
	}
	if now.Sub(l.all.first) > span {
		l.all = tries{first: now}
	}
	l.all.n++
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
	return 0, l.all.n > crowd
}

func (l *limiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, ip)
	l.all.n = max(l.all.n-1, 0)
}
