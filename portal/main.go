// dcportal: captive web portal for experimenting with the Dreamcatcher radio.
//
// Starts as root, opens the radio devices and port 80, then drops to an
// unprivileged user. Configuration: /etc/default/portal, overridden by
// /data/etc/portal.conf.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"log/syslog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var version = "0.1.0"

// lookupUser reads uid/gid from /etc/passwd (no cgo).
func lookupUser(name string) (int, int, error) {
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), ":")
		if len(p) >= 4 && p[0] == name {
			uid, err1 := strconv.Atoi(p[2])
			gid, err2 := strconv.Atoi(p[3])
			if err1 != nil || err2 != nil {
				return 0, 0, fmt.Errorf("bad passwd entry for %s", name)
			}
			return uid, gid, nil
		}
	}
	return 0, 0, fmt.Errorf("user %s not found", name)
}

func dropPrivileges(name string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	uid, gid, err := lookupUser(name)
	if err != nil {
		return err
	}
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return err
	}
	if err := syscall.Setgid(gid); err != nil {
		return err
	}
	return syscall.Setuid(uid)
}

func main() {
	defaults := flag.String("defaults", "/etc/default/portal", "default configuration")
	conf := flag.String("config", "/data/etc/portal.conf", "local configuration (overrides defaults)")
	flag.Parse()
	if w, err := syslog.New(syslog.LOG_INFO|syslog.LOG_DAEMON, "dcportal"); err == nil {
		log.SetOutput(w)
		log.SetFlags(0)
	}

	cfg := loadConfig(*defaults, *conf)
	ln, err := net.Listen("tcp4", cfg.Listen)
	if err != nil {
		log.Fatalf("listen %s: %v", cfg.Listen, err)
	}
	srv := newServer(cfg) // opens radio devices before dropping root
	if err := dropPrivileges(cfg.User); err != nil {
		log.Fatalf("drop privileges to %s: %v", cfg.User, err)
	}
	info := srv.eng.Info()
	log.Printf("dcportal %s on %s as %s (sx1280 ok=%v fw=%s, mixer ok=%v, tx=%v)",
		version, cfg.Listen, cfg.User, info.SX1280OK, info.SX1280FW, info.RFFCOK, cfg.TXEnabled)
	hs := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	log.Fatal(hs.Serve(ln))
}
