// Command flowshield-gateway runs the FlowShield data plane.
//
//	flowshield-gateway              run (configuration from env / FLOWSHIELD_CONFIG_FILE)
//	flowshield-gateway healthcheck  exit 0 if the admin /livez endpoint answers 200
//	flowshield-gateway validate     load and validate configuration, print the effective config
//	flowshield-gateway version
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/cpsync"
	"flowshield/gateway/internal/gateway"
	"flowshield/gateway/internal/logging"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			os.Exit(healthcheck())
		case "version":
			fmt.Println(version)
			return
		case "validate":
			cfg, err := config.Load(os.Environ())
			if err != nil {
				fmt.Fprintf(os.Stderr, "invalid configuration:\n%v\n", err)
				os.Exit(2)
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(cfg)
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q (use: healthcheck | validate | version)\n", os.Args[1])
			os.Exit(2)
		}
	}
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load(os.Environ())
	if err != nil {
		// Never start unprotected: invalid configuration is fatal (ADR-0010).
		fmt.Fprintf(os.Stderr, `{"level":"ERROR","msg":"invalid configuration; refusing to start","error":%q}`+"\n", err.Error())
		return 2
	}
	log := logging.New(os.Stdout, cfg.Logging.Level)
	g, err := gateway.New(cfg, log, version)
	if err != nil {
		log.Error("failed to build gateway", "error", err)
		return 2
	}
	var syncer *cpsync.Client
	if cfg.ControlPlane.Enabled() {
		if syncer, err = cpsync.New(cfg.ControlPlane, g, log, version); err != nil {
			log.Error("control plane client", "error", err)
			return 2
		}
		// Last-known-good first: a restart while the control plane is down
		// resumes with the configuration this gateway last applied. A broken
		// cache is reported and ignored (the local or no configuration stays).
		if err := syncer.LoadCache(); err != nil {
			log.Error("ignoring last-known-good configuration", "error", err)
		}
	}
	if err := g.Start(); err != nil {
		log.Error("failed to start", "error", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if syncer != nil {
		go syncer.Run(ctx)
	}
	<-ctx.Done()
	sctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownDelay+cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := g.Shutdown(sctx); err != nil {
		return 1
	}
	return 0
}

func healthcheck() int {
	addr := os.Getenv("FLOWSHIELD_ADMIN_LISTEN")
	if addr == "" {
		addr = ":8081"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(strings.Trim(host, "[]"), port) + "/livez")
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
