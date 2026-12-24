package main

import (
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"dreamcatcher/portal/radio"
)

//go:embed web
var webFS embed.FS

type Server struct {
	cfg     Config
	auth    *Auth
	eng     *radio.Engine
	started time.Time
	mux     *http.ServeMux

	subMu sync.Mutex
	subs  map[chan []byte]struct{}
}

func newServer(cfg Config) *Server {
	s := &Server{cfg: cfg, auth: newAuth(cfg.PIN), started: time.Now(), subs: map[chan []byte]struct{}{}}
	s.eng = radio.Open(s.broadcast)
	s.routes()
	return s
}

// ---- server-sent events ----

func (s *Server) broadcast(ev radio.Event) {
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	s.subMu.Lock()
	for ch := range s.subs {
		select {
		case ch <- b:
		default: // slow client: drop the event
		}
	}
	s.subMu.Unlock()
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ch := make(chan []byte, 64)
	s.subMu.Lock()
	s.subs[ch] = struct{}{}
	s.subMu.Unlock()
	defer func() {
		s.subMu.Lock()
		delete(s.subs, ch)
		s.subMu.Unlock()
	}()
	st, _ := json.Marshal(radio.Event{Type: "state", Data: s.eng.State()})
	fmt.Fprintf(w, "data: %s\n\n", st)
	fl.Flush()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(v)
}

// authed wraps API handlers: valid session, and a custom header on writes (CSRF).
func (s *Server) authed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.Valid(r) {
			fail(w, 401, errors.New("login required"))
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-DC") != "1" {
			fail(w, 403, errors.New("missing X-DC header"))
			return
		}
		h(w, r)
	}
}

func readFile(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ---- routes ----

func (s *Server) routes() {
	m := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(static))
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'")
		files.ServeHTTP(w, r)
	})
	m.HandleFunc("GET /api/captive", s.captiveAPI)
	m.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"authenticated": s.auth.Valid(r)})
	})
	m.HandleFunc("POST /api/login", s.login)
	m.HandleFunc("POST /api/logout", s.authed(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil {
			s.auth.Logout(c.Value)
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	m.HandleFunc("GET /api/events", s.authed(s.events))
	m.HandleFunc("GET /api/status", s.authed(s.status))
	m.HandleFunc("POST /api/lnb", s.authed(s.lnb))
	m.HandleFunc("POST /api/stop", s.authed(func(w http.ResponseWriter, r *http.Request) {
		s.eng.Stop()
		writeJSON(w, 200, s.eng.State())
	}))
	m.HandleFunc("POST /api/meter", s.authed(s.meter))
	m.HandleFunc("POST /api/sweep", s.authed(s.sweep))
	m.HandleFunc("POST /api/lora/rx", s.authed(s.loraRx))
	m.HandleFunc("POST /api/lora/tx", s.authed(s.loraTx))
	m.HandleFunc("POST /api/sx1280/raw", s.authed(s.rawSX))
	m.HandleFunc("GET /api/mixer/regs", s.authed(s.mixerRegs))
	m.HandleFunc("POST /api/mixer/reg", s.authed(s.mixerReg))
	s.mux = m
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var q struct {
		PIN string `json:"pin"`
	}
	if err := decode(r, &q); err != nil {
		fail(w, 400, err)
		return
	}
	tok, wait := s.auth.Login(clientIP(r), q.PIN)
	if tok == "" {
		if wait > 0 {
			writeJSON(w, 429, map[string]any{"error": fmt.Sprintf("too many attempts, wait %d s", int(wait.Seconds())+1)})
			return
		}
		time.Sleep(500 * time.Millisecond)
		fail(w, 401, errors.New("wrong PIN"))
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds())})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	temp := 0.0
	if v, err := strconv.Atoi(readFile("/sys/class/thermal/thermal_zone0/temp")); err == nil {
		temp = float64(v) / 1000
	}
	up := 0.0
	if f := strings.Fields(readFile("/proc/uptime")); len(f) > 0 {
		up, _ = strconv.ParseFloat(f[0], 64)
	}
	writeJSON(w, 200, map[string]any{
		"radio":      s.eng.Info(),
		"lnb":        s.eng.LNB.Status(),
		"engine":     s.eng.State(),
		"temp_c":     temp,
		"uptime_s":   int(up),
		"tx_enabled": s.cfg.TXEnabled,
		"tx_max_dbm": s.cfg.TXMaxDBm,
		"ssid":       s.cfg.SSID,
		"wpa":        s.cfg.Passphrase,
		"version":    version,
	})
}

func (s *Server) lnb(w http.ResponseWriter, r *http.Request) {
	var q struct {
		On    bool    `json:"on"`
		Volts float64 `json:"volts"`
		Tone  bool    `json:"tone"`
	}
	if err := decode(r, &q); err != nil {
		fail(w, 400, err)
		return
	}
	if q.On && s.eng.State()["state"] == "lora-tx" {
		fail(w, 409, errors.New("transmitting"))
		return
	}
	if err := s.eng.LNB.Set(q.On, q.Volts, q.Tone); err != nil {
		fail(w, 400, err)
		return
	}
	time.Sleep(50 * time.Millisecond)
	st := s.eng.LNB.Status()
	s.broadcast(radio.Event{Type: "lnb", Data: st})
	writeJSON(w, 200, st)
}

func (s *Server) meter(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Mode    string  `json:"mode"`
		FreqMHz float64 `json:"freq_mhz"`
	}
	if err := decode(r, &q); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.eng.Meter(q.Mode, q.FreqMHz); err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, s.eng.State())
}

func (s *Server) sweep(w http.ResponseWriter, r *http.Request) {
	var q radio.SweepReq
	if err := decode(r, &q); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.eng.Sweep(q); err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, s.eng.State())
}

func (s *Server) loraRx(w http.ResponseWriter, r *http.Request) {
	var q radio.RxReq
	if err := decode(r, &q); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.eng.LoRaRx(q); err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, s.eng.State())
}

// txAllowed enforces the transmit policy shared by the TX form and raw console.
func (s *Server) txAllowed() error {
	if !s.cfg.TXEnabled {
		return errors.New("transmit is disabled (set RADIO_TX_ENABLED=1 in /data/etc/portal.conf)")
	}
	if st := s.eng.LNB.Status(); st.OK && st.On {
		return errors.New("turn the LNB power off before transmitting")
	}
	return nil
}

func (s *Server) loraTx(w http.ResponseWriter, r *http.Request) {
	var q radio.TxReq
	if err := decode(r, &q); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.txAllowed(); err != nil {
		fail(w, 403, err)
		return
	}
	if q.PowerDBm > s.cfg.TXMaxDBm {
		fail(w, 403, fmt.Errorf("power above the configured maximum (%d dBm)", s.cfg.TXMaxDBm))
		return
	}
	if err := s.eng.LoRaTx(q); err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) rawSX(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Opcode string `json:"opcode"`
		Params string `json:"params"`
		Read   int    `json:"read"`
	}
	if err := decode(r, &q); err != nil {
		fail(w, 400, err)
		return
	}
	op, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(q.Opcode), "0x"), 16, 8)
	if err != nil {
		fail(w, 400, errors.New("opcode must be one hex byte"))
		return
	}
	params, err := hex.DecodeString(strings.Join(strings.Fields(q.Params), ""))
	if err != nil {
		fail(w, 400, errors.New("params must be hex bytes"))
		return
	}
	if radio.TXOpcodes[byte(op)] {
		if err := s.txAllowed(); err != nil {
			fail(w, 403, err)
			return
		}
	}
	rx, err := s.eng.RawSX(byte(op), params, q.Read)
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"response": hex.EncodeToString(rx)})
}

func (s *Server) mixerRegs(w http.ResponseWriter, r *http.Request) {
	regs, err := s.eng.MixerRegs()
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"regs": regs})
}

func (s *Server) mixerReg(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Reg   uint   `json:"reg"`
		Value uint16 `json:"value"`
	}
	if err := decode(r, &q); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.eng.MixerWrite(q.Reg, q.Value); err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- captive portal ----

// localHost is the board address the client reached us on.
func localHost(r *http.Request) string {
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		if h, _, err := net.SplitHostPort(a.String()); err == nil {
			return h
		}
	}
	return "10.42.0.1"
}

func (s *Server) isPortalHost(r *http.Request) bool {
	h := r.Host
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	return h == "" || h == localHost(r) || h == "dreamcatcher" || h == "dreamcatcher.local" || h == "radio.local"
}

// probeSuccess answers OS connectivity checks once the client has logged in,
// so the phone closes its captive-portal sheet and stays on the network.
func probeSuccess(w http.ResponseWriter, r *http.Request) bool {
	switch p := r.URL.Path; {
	case p == "/generate_204" || p == "/gen_204":
		w.WriteHeader(204)
	case p == "/hotspot-detect.html" || strings.HasPrefix(p, "/library/test/success"):
		io.WriteString(w, "<HTML><HEAD><TITLE>Success</TITLE></HEAD><BODY>Success</BODY></HTML>")
	case p == "/connecttest.txt":
		io.WriteString(w, "Microsoft Connect Test")
	case p == "/ncsi.txt":
		io.WriteString(w, "Microsoft NCSI")
	case p == "/success.txt":
		io.WriteString(w, "success\n")
	case p == "/canonical.html":
		io.WriteString(w, `<meta http-equiv="refresh" content="0;url=https://support.mozilla.org/kb/captive-portal"/>`)
	default:
		return false
	}
	return true
}

// captiveAPI implements RFC 8908 (advertised by DHCP option 114).
func (s *Server) captiveAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/captive+json")
	w.Header().Set("Cache-Control", "private")
	json.NewEncoder(w).Encode(map[string]any{
		"captive":         !s.auth.IPAuthed(clientIP(r)),
		"user-portal-url": "http://" + localHost(r) + "/",
	})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.isPortalHost(r) {
		if s.auth.IPAuthed(clientIP(r)) && probeSuccess(w, r) {
			return
		}
		http.Redirect(w, r, "http://"+localHost(r)+"/", http.StatusFound)
		return
	}
	s.mux.ServeHTTP(w, r)
}
