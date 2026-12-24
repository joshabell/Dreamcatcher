package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	sessionCookie = "dc_session"
	sessionTTL    = 12 * time.Hour
	maxFailures   = 5
)

type session struct {
	ip      string
	expires time.Time
}

type failState struct {
	count  int
	until  time.Time
	strike int
}

// Auth implements PIN login with per-IP lockout and IP-bound sessions.
type Auth struct {
	pin      string
	mu       sync.Mutex
	sessions map[string]session
	fails    map[string]*failState
}

func newAuth(pin string) *Auth {
	return &Auth{pin: pin, sessions: map[string]session{}, fails: map[string]*failState{}}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Login checks a PIN. It returns a session token, or the remaining lockout.
func (a *Auth) Login(ip, pin string) (string, time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	f := a.fails[ip]
	if f != nil && now.Before(f.until) {
		return "", f.until.Sub(now)
	}
	if subtle.ConstantTimeCompare([]byte(pin), []byte(a.pin)) != 1 {
		if f == nil {
			f = &failState{}
			a.fails[ip] = f
		}
		f.count++
		if f.count >= maxFailures {
			f.strike++
			f.count = 0
			f.until = now.Add(time.Duration(30*(1<<min(f.strike-1, 5))) * time.Second)
			return "", f.until.Sub(now)
		}
		return "", 0
	}
	delete(a.fails, ip)
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	a.sessions[tok] = session{ip: ip, expires: now.Add(sessionTTL)}
	return tok, 0
}

func (a *Auth) Logout(tok string) {
	a.mu.Lock()
	delete(a.sessions, tok)
	a.mu.Unlock()
}

// Valid reports whether the request carries a live session from its own IP.
func (a *Auth) Valid(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[c.Value]
	if !ok || time.Now().After(s.expires) {
		delete(a.sessions, c.Value)
		return false
	}
	return s.ip == clientIP(r)
}

// IPAuthed reports whether any live session belongs to ip (captive probes carry no cookie).
func (a *Auth) IPAuthed(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for t, s := range a.sessions {
		if now.After(s.expires) {
			delete(a.sessions, t)
			continue
		}
		if s.ip == ip {
			return true
		}
	}
	return false
}
