// Command scc, uygulamanin tek binary'sidir. Alt komutlar:
//
//	scc api               HTTP API'yi baslatir
//	scc migrate           veritabani migration'larini uygular
//	scc healthcheck <url> url 200 donerse 0, donmezse 1 ile cikar (container healthcheck'i)
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/logger"
)

const usage = "kullanim: scc <api|migrate|healthcheck <url>>"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stderr)
	stop()
	os.Exit(code)
}

// run, alt komutu calistirir ve surecin cikis kodunu doner:
// 0 basari, 1 calisma hatasi, 2 hatali kullanim.
func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "healthcheck":
		if len(args) != 2 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		if err := runHealthcheck(ctx, args[1], 2*time.Second); err != nil {
			fmt.Fprintln(stderr, "scc healthcheck:", err)
			return 1
		}
		return 0
	case "api", "migrate":
		cfg, err := config.Load(getenv)
		if err != nil {
			fmt.Fprintln(stderr, "scc: config hatali:", err)
			return 1
		}
		if cfg.DatabaseURL == "" {
			fmt.Fprintln(stderr, "scc: DATABASE_URL zorunlu")
			return 1
		}
		log := logger.New(os.Stdout, cfg.LogLevel)
		if args[0] == "api" {
			err = runAPI(ctx, cfg, log)
		} else {
			err = runMigrate(cfg, log)
		}
		if err != nil {
			fmt.Fprintf(stderr, "scc %s: %v\n", args[0], err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
}
