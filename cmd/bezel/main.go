// Command bezel serves a rotary-dial homelab dashboard.
//
//	bezel                       serve, reading ./config.yml (or $BEZEL_CONFIG)
//	bezel -config /path/x.yml   serve with another config
//	bezel check                 validate the config and exit
//	bezel hash-password         make a password hash for auth.password_hash
//	bezel version               print the version
//	bezel -healthcheck          probe a running server (for Docker)
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"gitlab.com/niharokz/bezel/internal/auth"
	"gitlab.com/niharokz/bezel/internal/config"
	"gitlab.com/niharokz/bezel/internal/plugin"
	"gitlab.com/niharokz/bezel/internal/server"
	_ "gitlab.com/niharokz/bezel/plugins/all"
)

var version = "dev" // set at build time with -ldflags "-X main.version=..."

// main reads the flags, loads the config and starts the server, or does one small job and ends.
func main() {
	def := os.Getenv("BEZEL_CONFIG")
	if def == "" {
		def = "config.yml"
	}
	cfgPath := flag.String("config", def, "path to config.yml")
	health := flag.Bool("healthcheck", false, "probe the local server and exit 0 or 1")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "bezel %s — a rotary-dial homelab dashboard\n\n", version)
		fmt.Fprintln(os.Stderr, "usage: bezel [-config config.yml] [check | hash-password | version]")
		flag.PrintDefaults()
	}
	flag.Parse()

	switch flag.Arg(0) {
	case "version":
		fmt.Println(version)
		return
	case "hash-password":
		hashPassword()
		return
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bezel:", err)
		os.Exit(1)
	}

	if *health {
		addr := cfg.Listen
		if strings.HasPrefix(addr, ":") {
			addr = "127.0.0.1" + addr
		}
		resp, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://" + addr + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}

	srv, err := server.New(cfg, version)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bezel:", err)
		os.Exit(1)
	}
	if flag.Arg(0) == "check" {
		fmt.Printf("config OK — %d group(s), %d plugin(s); plugin types available: %s\n",
			len(cfg.Groups), len(cfg.Plugins), strings.Join(plugin.Types(), ", "))
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := srv.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "bezel:", err)
		os.Exit(1)
	}
}

// hashPassword reads a password (twice when typed at a terminal) and prints
// a hash. Piping works too: echo -n 'secret' | bezel hash-password
func hashPassword() {
	in := bufio.NewReader(os.Stdin)
	tty := isTerminal()
	read := func(prompt string) string {
		if tty {
			fmt.Fprint(os.Stderr, prompt)
			echo(false)
			defer func() { echo(true); fmt.Fprintln(os.Stderr) }()
		}
		s, _ := in.ReadString('\n')
		return strings.TrimRight(s, "\r\n")
	}
	pw := read("Password: ")
	if tty && read("Again: ") != pw {
		fmt.Fprintln(os.Stderr, "bezel: the two passwords differ")
		os.Exit(1)
	}
	h, err := auth.HashPassword(pw)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bezel:", err)
		os.Exit(1)
	}
	fmt.Println(h)
}
