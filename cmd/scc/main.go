// Command scc, uygulamanin tek binary'sidir. Alt komutlar:
//
//	scc api               HTTP API'yi baslatir
//	scc worker            gonderim worker'ini baslatir (kanal basina dispatcher)
//	scc migrate           veritabani migration'larini uygular
//	scc seed [--reset]    demo verisini yazar (--reset: once siler)
//	scc demo withdraw-consent <kampanya-id> [sayi]
//	                      gonderim surerken alicilarin iznini kaldirir (varsayilan 6, en fazla 100)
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
	// Saat dilimi verisi binary'ye gomulur: distroless imajda /usr/share/zoneinfo yok.
	_ "time/tzdata"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/logger"
)

const usage = "kullanim: scc <api|worker|migrate|seed [--reset]|demo withdraw-consent <kampanya-id> [sayi]|healthcheck <url>|eval>"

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
	case "eval":
		// Veritabani gerekmez; LLM ayarlari api servisiyle aynidir (D75).
		cfg, err := config.Load(getenv)
		if err != nil {
			fmt.Fprintln(stderr, "scc: config hatali:", err)
			return 1
		}
		return runEval(ctx, os.Stdout, newLLMClient(cfg.LLM))
	case "api", "worker", "migrate", "seed", "demo":
		var demo withdrawArgs
		if args[0] == "demo" {
			var err error
			if demo, err = parseDemo(args); err != nil {
				fmt.Fprintln(stderr, usage)
				return 2
			}
		}
		reset := false
		if args[0] == "seed" && len(args) > 1 {
			if len(args) != 2 || args[1] != "--reset" {
				fmt.Fprintln(stderr, usage)
				return 2
			}
			reset = true
		}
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
		switch args[0] {
		case "api":
			err = runAPI(ctx, cfg, log)
		case "worker":
			err = runWorker(ctx, cfg, log)
		case "migrate":
			err = runMigrate(cfg, log)
		case "seed":
			err = runSeed(ctx, cfg, log, reset)
		case "demo":
			err = runDemo(ctx, cfg, log, demo)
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
