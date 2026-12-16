// Package auth handles dashboard logins: a local admin (and optional viewer)
// whose passwords live in Kubernetes Secrets, server-side sessions in an
// HttpOnly cookie, and basic auth for scripts.
//
// No password set means nobody can log in as admin: the dashboard stays
// read-only and nothing can be approved. That is the safe default.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Roles.
const (
	RoleAdmin  = "admin"  // approve fixes, change settings
	RoleViewer = "viewer" // read only
)

// CookieName is the session cookie.
const CookieName = "sophron_session"

// User is who is calling.
type User struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// CanApprove reports whether the user may approve or deny fixes.
func (u User) CanApprove() bool { return u.Role == RoleAdmin }

type account struct {
	name, role, password string
}

type session struct {
	user    User
	expires time.Time
}

// Auth checks passwords and keeps sessions.
type Auth struct {
	accounts []account
	ttl      time.Duration
	insecure bool

	mu       sync.Mutex
	sessions map[string]session
	failures map[string][]time.Time // per client IP, for rate limiting
}

// Config says where the passwords are.
type Config struct {
	AdminPasswordFile  string // e.g. /etc/sophron/admin/password
	ViewerPasswordFile string // optional
	SessionTTL         time.Duration
	// Lab only: let the session cookie work over plain http on a public
	// address (browsers drop Secure cookies there). Never in production.
	InsecureHTTP bool
}

// New reads the password files. Missing files are fine: that account is off.
func New(c Config) (*Auth, error) {
	a := &Auth{ttl: c.SessionTTL, insecure: c.InsecureHTTP, sessions: map[string]session{}, failures: map[string][]time.Time{}}
	if a.ttl == 0 {
		a.ttl = 12 * time.Hour
	}
	for _, x := range []struct{ name, role, file string }{
		{"admin", RoleAdmin, c.AdminPasswordFile},
		{"viewer", RoleViewer, c.ViewerPasswordFile},
	} {
		if x.file == "" {
			continue
		}
		b, err := os.ReadFile(x.file) //nolint:gosec // path comes from the operator's flag
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if pw := strings.TrimSpace(string(b)); pw != "" {
			if len(pw) < 12 {
				return nil, errors.New("the " + x.name + " password must be at least 12 characters")
			}
			if len(pw) > maxSecret {
				return nil, errors.New("the " + x.name + " password must be at most 512 characters")
			}
			a.accounts = append(a.accounts, account{x.name, x.role, pw})
		}
	}
	return a, nil
}

// Enabled reports whether any account can log in.
func (a *Auth) Enabled() bool { return a != nil && len(a.accounts) > 0 }

// maxSecret is the longest name or password accepted.
const maxSecret = 512

// same compares two strings in constant time, including their length:
// ConstantTimeCompare returns early on different lengths, which would tell
// a guesser how long the password is. Both are copied into fixed-size
// buffers, so every comparison does the same work.
func same(x, y string) bool {
	if len(x) > maxSecret || len(y) > maxSecret {
		return false
	}
	var a, b [maxSecret]byte
	copy(a[:], x)
	copy(b[:], y)
	eq := subtle.ConstantTimeCompare(a[:], b[:]) & subtle.ConstantTimeEq(int32(len(x)), int32(len(y))) //nolint:gosec // both lengths are at most 512
	return eq == 1
}

// Check verifies a name and password, in constant time.
func (a *Auth) Check(name, password string) (User, bool) {
	var found *account
	for i := range a.accounts {
		ok := same(a.accounts[i].name, name)
		ok = same(a.accounts[i].password, password) && ok
		if ok {
			found = &a.accounts[i]
		}
	}
	if found == nil {
		return User{}, false
	}
	return User{Name: found.name, Role: found.role}, true
}

// ErrTooManyAttempts slows down password guessing.
var ErrTooManyAttempts = errors.New("too many failed logins; wait a minute")

// maxFailures is how many wrong passwords one address may send per minute,
// through the login form and basic auth together.
const maxFailures = 5

// blocked reports whether ip has failed too often in the last minute. It
// also forgets old failures, so the map can't grow without bound.
func (a *Auth) blocked(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if len(a.failures) > 1000 {
		for k, ts := range a.failures {
			if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= time.Minute {
				delete(a.failures, k)
			}
		}
	}
	recent := a.failures[ip][:0]
	for _, t := range a.failures[ip] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(a.failures, ip)
	} else {
		a.failures[ip] = recent
	}
	return len(recent) >= maxFailures
}

func (a *Auth) failed(ip string) {
	a.mu.Lock()
	a.failures[ip] = append(a.failures[ip], time.Now())
	a.mu.Unlock()
}

// Login checks the password and starts a session.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request, name, password string) (User, error) {
	ip := clientIP(r)
	if a.blocked(ip) {
		return User{}, ErrTooManyAttempts
	}
	u, ok := a.Check(name, password)
	if !ok {
		a.failed(ip)
		return User{}, errors.New("wrong name or password")
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return User{}, err
	}
	token := hex.EncodeToString(b)
	a.mu.Lock()
	// Drop expired sessions now and then, so abandoned ones don't pile up.
	if len(a.sessions) > 100 {
		now := time.Now()
		for k, s := range a.sessions {
			if now.After(s.expires) {
				delete(a.sessions, k)
			}
		}
	}
	a.sessions[token] = session{user: u, expires: time.Now().Add(a.ttl)}
	a.mu.Unlock()
	// Secure always: browsers treat http://localhost (port-forward, SSM
	// tunnel) as secure, and anything else should be behind HTTPS anyway.
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: token, Path: "/", HttpOnly: true, Secure: !a.insecure, //nolint:gosec // Secure unless the lab-only InsecureHTTP switch is on
		SameSite: http.SameSiteStrictMode, MaxAge: int(a.ttl.Seconds())})
	return u, nil
}

// Logout ends the session.
func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
	}
	// Same Secure setting as the login cookie, or a lab browser on plain
	// http would ignore this and keep the old cookie.
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: !a.insecure, //nolint:gosec // matches Login
		SameSite: http.SameSiteStrictMode})
}

// UserFrom finds the caller: a session cookie, or basic auth (for scripts).
func (a *Auth) UserFrom(r *http.Request) (User, bool) {
	if !a.Enabled() {
		return User{}, false
	}
	if c, err := r.Cookie(CookieName); err == nil {
		a.mu.Lock()
		s, ok := a.sessions[c.Value]
		if ok && time.Now().After(s.expires) {
			delete(a.sessions, c.Value)
			ok = false
		}
		a.mu.Unlock()
		if ok {
			return s.user, true
		}
	}
	if name, pw, ok := r.BasicAuth(); ok {
		// Basic auth gets the same per-address limit as the login form;
		// otherwise a script could guess passwords without slowing down.
		ip := clientIP(r)
		if a.blocked(ip) {
			return User{}, false
		}
		u, ok := a.Check(name, pw)
		if !ok {
			a.failed(ip)
		}
		return u, ok
	}
	return User{}, false
}

type ctxKey struct{}

// WithUser stores the caller in the request context.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// FromContext returns the caller set by the middleware.
func FromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
