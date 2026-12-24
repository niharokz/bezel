package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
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
