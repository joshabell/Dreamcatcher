package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// Config comes from /etc/default/portal, overridden by /data/etc/portal.conf
// (shell-style KEY=VALUE lines, also sourced by /etc/init.d/S41wifi).
type Config struct {
	PIN        string
	TXEnabled  bool
	TXMaxDBm   int
	Listen     string
	User       string
	SSID       string
	Passphrase bool // whether the AP uses WPA2 (value itself is not kept)
}

func parseConf(path string, kv map[string]string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		kv[strings.TrimSpace(k)] = v
	}
}

func loadConfig(paths ...string) Config {
	kv := map[string]string{}
	for _, p := range paths {
		parseConf(p, kv)
	}
	c := Config{PIN: "0000", Listen: ":80", User: "radio", TXMaxDBm: 0}
	if v, ok := kv["PORTAL_PIN"]; ok && v != "" {
		c.PIN = v
	}
	if v := kv["PORTAL_LISTEN"]; v != "" {
		c.Listen = v
	}
	if v := kv["PORTAL_USER"]; v != "" {
		c.User = v
	}
	c.TXEnabled = kv["RADIO_TX_ENABLED"] == "1"
	if v, err := strconv.Atoi(kv["RADIO_TX_MAX_DBM"]); err == nil && v >= -18 && v <= 13 {
		c.TXMaxDBm = v
	}
	c.SSID = kv["WIFI_SSID"]
	c.Passphrase = len(kv["WIFI_PASSPHRASE"]) >= 8
	return c
}
