package main

import (
	"aegis-intelligence/pkg/release"
	"aegis/bridge/windows/service"
	"aegis/internal/app"
	"aegis/internal/config"
	"aegis/internal/daemon"
	"aegis/internal/intelligence"
	"aegis/transport/local"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"
)

func main() {
	if e := run(os.Args[1:]); e != nil {
		slog.Error("backend failed", "error", e)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: aegisd version | config init/validate --config PATH | run --dev --config PATH --upstream IP:PORT")
	}
	if args[0] == "service" {
		return service.Command(args[1:])
	}
	if args[0] == "guard-lab" {
		if len(args) != 1 {
			return fmt.Errorf("guard-lab does not accept paths or endpoints")
		}
		return runGuardLab(os.Stdin, os.Stdout)
	}
	if args[0] == "version" {
		fmt.Println("aegis 0.1.0 phase4b protocol1 schema1")
		return nil
	}
	f := flag.NewFlagSet("aegisd", flag.ContinueOnError)
	path := f.String("config", "state/config.json", "configuration path")
	dev := f.Bool("dev", false, "unattached development resolver")
	control := f.Bool("control", false, "enable authenticated local control host")
	endpoint := f.String("endpoint", "", "local development IPC endpoint")
	upstream := f.String("upstream", "", "explicit numeric upstream")
	repository := f.String("repository", "", "trusted GitHub owner/repository")
	publicKeyFile := f.String("public-key-file", "", "independently trusted base64 public key file")
	listen := f.String("listen", "", "loopback DNS address")
	if args[0] == "config" {
		if len(args) < 2 {
			return fmt.Errorf("config init or validate required")
		}
		if e := f.Parse(args[2:]); e != nil {
			return e
		}
		store := config.NewStore(*path)
		switch args[1] {
		case "init":
			return store.Init()
		case "set-intelligence-trust":
			if *repository == "" || *publicKeyFile == "" {
				return fmt.Errorf("repository and independently trusted public key file required")
			}
			file, e := os.Open(*publicKeyFile)
			if e != nil {
				return e
			}
			b, e := io.ReadAll(io.LimitReader(file, 4097))
			file.Close()
			if e != nil || len(b) > 4096 {
				return fmt.Errorf("invalid public key file")
			}
			key, e := release.Public(string(b))
			if e != nil {
				return e
			}
			trust := intelligence.Trust{Repository: *repository, KeyID: release.KeyID(key), PublicKey: string(b)}
			if e = trust.Validate(); e != nil {
				return e
			}
			return store.Update(func(c *config.Config) error { c.Intelligence = trust; return nil })
		case "validate":
			_, e := store.Load()
			return e
		default:
			return fmt.Errorf("unknown config operation")
		}
	}
	if args[0] != "run" {
		return fmt.Errorf("unknown command")
	}
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if !*dev {
		return fmt.Errorf("FEATURE_UNSUPPORTED: production bridge is not implemented; use --dev")
	}
	if *control {
		if *endpoint == "" {
			if runtime.GOOS == "windows" {
				*endpoint = local.DevelopmentPipe
			} else {
				absolute, e := filepath.Abs(filepath.Join(filepath.Dir(*path), "ipc", "control.sock"))
				if e != nil {
					return e
				}
				*endpoint = absolute
			}
		}
		return runControl(*path, *endpoint, *upstream, *listen)
	}
	c, e := config.NewStore(*path).Load()
	if e != nil {
		return e
	}
	if *upstream != "" {
		c.DNS.Upstream = *upstream
	}
	if *listen != "" {
		c.DNS.Listen = *listen
	}
	h, e := app.NewDevelopment(c, *path)
	if e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), stopSignals()...)
	defer cancel()
	if e = h.Start(ctx); e != nil {
		return e
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"process_id": os.Getpid(), "dns_listen": h.DNS.Address(), "health": h.Health(), "modules": h.Status()})
	slog.Info("development resolver running; no system attachment")
	reload := make(chan os.Signal, 1)
	if signals := reloadSignals(); len(signals) > 0 {
		signal.Notify(reload, signals...)
		defer signal.Stop(reload)
	}
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-reload:
			next, err := config.NewStore(*path).Load()
			if err == nil {
				if *upstream != "" {
					next.DNS.Upstream = *upstream
				}
				if *listen != "" {
					next.DNS.Listen = *listen
				}
				err = h.Reload(next)
			}
			if err != nil {
				slog.Warn("configuration reload rejected", "reason_code", "INVALID_OR_LOCKED_CONFIGURATION")
			} else {
				slog.Info("configuration reloaded")
			}
		}
	}

	stop, cancelStop := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelStop()
	return h.Stop(stop)
}

func runControl(path, endpoint, upstream, listen string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), stopSignals()...)
	defer cancel()
	r, e := daemon.Start(ctx, path, endpoint, func(c *config.Config) {
		if upstream != "" {
			c.DNS.Upstream = upstream
		}
		if listen != "" {
			c.DNS.Listen = listen
		}
	})
	if e != nil {
		return e
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"process_id": os.Getpid(), "dns_listen": r.Host.DNS.Address(), "control_endpoint": endpoint, "system_wide_enforced": false})
	select {
	case <-ctx.Done():
	case <-r.Done():
	}
	stop, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	return r.Stop(stop)
}
