package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "correct horse") || CheckPassword(h, "wrong horse") || CheckPassword("garbage", "x") {
		t.Fatal("password check misbehaves")
	}
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("short passwords should be refused")
	}
}

func TestLoginSessionAndLockout(t *testing.T) {
	h, _ := HashPassword("correct horse")
	a := New(h, strings.Repeat("s", 32), 1, false)

	post := func(pw string) (*httptest.ResponseRecorder, string) {
		r := httptest.NewRequest("POST", "/login", strings.NewReader(url.Values{"password": {pw}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = "192.0.2.7:1234"
		w := httptest.NewRecorder()
		return w, a.Login(w, r)
	}

	w, msg := post("correct horse")
	if msg != "" {
		t.Fatalf("login failed: %s", msg)
	}
	req := httptest.NewRequest("GET", "/", nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	if !a.Valid(req) {
		t.Fatal("fresh session should be valid")
	}
	forged := httptest.NewRequest("GET", "/", nil)
	forged.AddCookie(&http.Cookie{Name: CookieName, Value: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"})
	if a.Valid(forged) {
		t.Fatal("forged cookie accepted")
	}

	for i := 0; i < maxTries; i++ {
		post("nope")
	}
	if _, msg := post("correct horse"); !strings.Contains(msg, "Too many") {
		t.Fatalf("expected a lockout, got %q", msg)
	}
}

func TestSameOrigin(t *testing.T) {
	r := httptest.NewRequest("POST", "https://home.example/login", nil)
	r.Host = "home.example"
	r.Header.Set("Origin", "https://evil.example")
	if SameOrigin(r) {
		t.Fatal("cross-site post allowed")
	}
	r.Header.Set("Origin", "https://home.example")
	if !SameOrigin(r) {
		t.Fatal("same-site post refused")
	}
}

func attempt(a *Auth, from, pw string) (*httptest.ResponseRecorder, string) {
	r := httptest.NewRequest("POST", "/login", strings.NewReader(url.Values{"password": {pw}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Real-IP", from)
	w := httptest.NewRecorder()
	return w, a.Login(w, r)
}

func TestManyAtOnceGetNoMoreTries(t *testing.T) {
	h, _ := HashPassword("correct horse")
	a := New(h, strings.Repeat("s", 32), 1, true)
	var tried atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, msg := attempt(a, "192.0.2.7", "nope"); strings.Contains(msg, "didn't work") {
				tried.Add(1)
			}
		}()
	}
	wg.Wait()
	if n := tried.Load(); n != maxTries {
		t.Errorf("%d passwords were tried, want %d", n, maxTries)
	}
	if _, msg := attempt(a, "192.0.2.8", "correct horse"); msg != "" {
		t.Errorf("somebody else is locked out too: %s", msg)
	}
}

func TestTheLastTryMayBeRight(t *testing.T) {
	h, _ := HashPassword("correct horse")
	a := New(h, strings.Repeat("s", 32), 1, true)
	for range maxTries - 1 {
		attempt(a, "192.0.2.7", "nope")
	}
	for range 2 {
		if _, msg := attempt(a, "192.0.2.7", "correct horse"); msg != "" {
			t.Fatalf("locked out: %s", msg)
		}
	}
}

func TestGroup(t *testing.T) {
	for in, want := range map[string]string{
		"192.0.2.7": "192.0.2.7", "::ffff:192.0.2.7": "192.0.2.7", "2001:db8:1:2:3::4": "2001:db8:1:2::/64", "2001:db8:1:2:ffff::9": "2001:db8:1:2::/64",
		"fe80::1%eth0": "fe80::/64", "strange": "strange",
	} {
		if got := group(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.1:99"
	r.Header.Set("CF-Connecting-IP", "made up")
	if got := (&Auth{trustProxy: true}).clientIP(r); got != "192.0.2.1" {
		t.Errorf("a header that is no address is taken: %s", got)
	}
	r.Header.Set("X-Forwarded-For", "198.51.100.9, 192.0.2.50")
	if got := (&Auth{trustProxy: true}).clientIP(r); got != "192.0.2.50" {
		t.Errorf("the client chooses its own address: %s", got)
	}
}

func TestCrowdSlowsChecksButLocksNobody(t *testing.T) {
	l := newLimiter()
	for i := range crowd + 1 {
		wait, slow := l.take(string(rune('a' + i)))
		if wait > 0 || slow != (i == crowd) {
			t.Fatalf("try %d: wait %v, slow %v", i, wait, slow)
		}
	}
	l.all.first = time.Now().Add(-span - time.Second)
	if _, slow := l.take("z"); slow {
		t.Error("still slow after the time is over")
	}
}

func TestNewPasswordEndsEverySession(t *testing.T) {
	secret := strings.Repeat("s", 32)
	h1, _ := HashPassword("correct horse")
	h2, _ := HashPassword("another horse")
	w, msg := attempt(New(h1, secret, 1, true), "192.0.2.7", "correct horse")
	if msg != "" {
		t.Fatal(msg)
	}
	r := httptest.NewRequest("GET", "/", nil)
	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
	}
	if !New(h1, secret, 1, true).Valid(r) {
		t.Error("a restart ends the session")
	}
	if New(h2, secret, 1, true).Valid(r) {
		t.Error("the session is still valid with a new password")
	}
}
