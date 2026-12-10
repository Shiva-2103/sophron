package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, pw string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(p, []byte(pw+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoginSessionAndBasic(t *testing.T) {
	a, err := New(Config{AdminPasswordFile: write(t, "correct-horse-1"), ViewerPasswordFile: write(t, "viewer-password-1")})
	if err != nil || !a.Enabled() {
		t.Fatalf("new: %v", err)
	}
	rec := httptest.NewRecorder()
	u, err := a.Login(rec, httptest.NewRequest("POST", "/", nil), "admin", "correct-horse-1")
	if err != nil || u.Role != RoleAdmin || !u.CanApprove() {
		t.Fatalf("login: %+v %v", u, err)
	}
	c := rec.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie not hardened: %+v", c)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(c)
	if got, ok := a.UserFrom(r); !ok || got.Name != "admin" {
		t.Errorf("session not recognised: %+v %v", got, ok)
	}
	r = httptest.NewRequest("GET", "/", nil)
	r.SetBasicAuth("viewer", "viewer-password-1")
	if got, ok := a.UserFrom(r); !ok || got.CanApprove() {
		t.Errorf("viewer: %+v %v", got, ok)
	}
	a.Logout(httptest.NewRecorder(), func() *http.Request { r := httptest.NewRequest("GET", "/", nil); r.AddCookie(c); return r }())
	r = httptest.NewRequest("GET", "/", nil)
	r.AddCookie(c)
	if _, ok := a.UserFrom(r); ok {
		t.Error("session should end at logout")
	}
}

func TestRateLimitAndRules(t *testing.T) {
	a, _ := New(Config{AdminPasswordFile: write(t, "correct-horse-1")})
	for i := 0; i < 5; i++ {
		if _, err := a.Login(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), "admin", "nope"); err == nil {
			t.Fatal("wrong password accepted")
		}
	}
	if _, err := a.Login(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), "admin", "correct-horse-1"); !errors.Is(err, ErrTooManyAttempts) {
		t.Errorf("want rate limit after 5 failures, got %v", err)
	}
	if _, err := New(Config{AdminPasswordFile: write(t, "short")}); err == nil {
		t.Error("a short password should be refused")
	}
	if off, _ := New(Config{AdminPasswordFile: filepath.Join(t.TempDir(), "missing")}); off.Enabled() {
		t.Error("no password file: login off")
	}
}

func TestBasicAuthIsRateLimited(t *testing.T) {
	a, _ := New(Config{AdminPasswordFile: write(t, "correct-horse-1")})
	try := func(pw string) bool {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetBasicAuth("admin", pw)
		_, ok := a.UserFrom(r)
		return ok
	}
	for i := 0; i < maxFailures; i++ {
		if try("wrong") {
			t.Fatal("wrong password accepted")
		}
	}
	if try("correct-horse-1") {
		t.Error("after 5 wrong basic-auth passwords the right one must wait a minute too")
	}
	// The login form shares the same limit.
	if _, err := a.Login(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), "admin", "correct-horse-1"); !errors.Is(err, ErrTooManyAttempts) {
		t.Errorf("login form should be blocked too: %v", err)
	}
}

func TestPasswordLengthDoesNotMatter(t *testing.T) {
	a, _ := New(Config{AdminPasswordFile: write(t, "correct-horse-1")})
	for _, pw := range []string{"", "c", "correct-horse-", "correct-horse-11", "correct-horse-1 "} {
		if _, ok := a.Check("admin", pw); ok {
			t.Errorf("%q accepted", pw)
		}
	}
	if _, ok := a.Check("admin", "correct-horse-1"); !ok {
		t.Error("right password refused")
	}
	if !same("abc", "abc") || same("abc", "abcd") || same("", "a") || same("abc\x00", "abc") {
		t.Error("same() is wrong")
	}
	long := strings.Repeat("x", maxSecret+1)
	if same(long, long) {
		t.Error("over-long input must never match")
	}
	if _, err := New(Config{AdminPasswordFile: write(t, long)}); err == nil {
		t.Error("an over-long password file should be refused")
	}
}

func TestLogoutCookieMatchesLoginCookie(t *testing.T) {
	for _, insecure := range []bool{false, true} {
		a, _ := New(Config{AdminPasswordFile: write(t, "correct-horse-1"), InsecureHTTP: insecure})
		rec := httptest.NewRecorder()
		a.Logout(rec, httptest.NewRequest("POST", "/", nil))
		c := rec.Result().Cookies()[0]
		if c.Secure == insecure || c.MaxAge >= 0 || !c.HttpOnly {
			t.Errorf("insecure=%v: logout cookie %+v", insecure, c)
		}
	}
}

func TestOldFailuresAndSessionsAreForgotten(t *testing.T) {
	a, _ := New(Config{AdminPasswordFile: write(t, "correct-horse-1"), SessionTTL: time.Millisecond})
	old := time.Now().Add(-2 * time.Minute)
	for i := 0; i < 1500; i++ {
		a.failures[strconv.Itoa(i)] = []time.Time{old}
	}
	a.blocked("10.0.0.1")
	if len(a.failures) != 0 {
		t.Errorf("stale failures kept: %d", len(a.failures))
	}
	for i := 0; i < 150; i++ {
		a.sessions[strconv.Itoa(i)] = session{expires: old}
	}
	if _, err := a.Login(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), "admin", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	if len(a.sessions) != 1 {
		t.Errorf("expired sessions kept: %d", len(a.sessions))
	}
}
