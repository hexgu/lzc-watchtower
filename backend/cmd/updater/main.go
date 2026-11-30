// Command updater is the LazyCat Watchtower backend.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "golang.org/x/crypto/x509roots/fallback"

	"github.com/hexgu/lzc-watchtower/internal/config"
	"github.com/hexgu/lzc-watchtower/internal/engine"
	"github.com/hexgu/lzc-watchtower/internal/httpapi"
	"github.com/hexgu/lzc-watchtower/internal/pkgserve"
	"github.com/hexgu/lzc-watchtower/internal/platform"
	"github.com/hexgu/lzc-watchtower/internal/store"
	"github.com/hexgu/lzc-watchtower/internal/web"
)

var version = "dev"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load(version)
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	if err := cfg.EnsureDirs(); err != nil {
		log.Error("prepare state dir", "err", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.DBDir())
	if err != nil {
		log.Error("open database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	var prov platform.Provider
	if cfg.Demo {
		prov = platform.NewMock()
		log.Info("running in demo mode with mock platform")
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		prov, err = platform.Connect(ctx)
		cancel()
		if err != nil {
			log.Error("connect platform", "err", err)
			os.Exit(1)
		}
		defer prov.Close()
	}

	hub := engine.NewHub()
	pkgs := pkgserve.New()
	eng, err := engine.New(cfg, st, prov, hub, pkgs)
	if err != nil {
		log.Error("init engine", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.Demo {
		if err := eng.SeedDemo(ctx); err != nil {
			log.Error("seed demo", "err", err)
			os.Exit(1)
		}
	}
	eng.StartScheduler(ctx)

	go func() {
		t := time.NewTicker(5 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				pkgs.GC()
			}
		}
	}()

	if !web.HasIndex() {
		log.Warn("embedded frontend is a placeholder; run ./build.sh to build the SPA")
	}

	handler := httpapi.New(cfg, st, eng, hub, pkgs, prov).Handler()
	srv := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Info("watchtower listening", "addr", cfg.Addr, "version", version, "demo", cfg.Demo)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("serve", "err", err)
			stop()
		}
	}()

	if !cfg.Demo {
		go func() {
			checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			if err := prov.Ping(checkCtx); err != nil {
				log.Warn("platform gateway ping failed", "err", err)
			} else {
				log.Info("platform gateway ok")
			}
			entries, err := os.ReadDir(cfg.LPKDir)
			if err != nil {
				log.Warn("lpks directory unavailable", "path", cfg.LPKDir, "err", err)
			} else {
				n := 0
				for _, e := range entries {
					if strings.HasSuffix(e.Name(), ".lpk") {
						n++
					}
				}
				log.Info("lpks visible", "path", cfg.LPKDir, "lpks", n)
			}
			if uid := eng.OperatorUID(); uid == "" {
				log.Info("waiting for first admin login to record operator uid")
				return
			}
			if err := eng.Refresh(checkCtx); err != nil {
				log.Warn("initial inventory failed", "err", err)
				return
			}
			if apps, err := st.ListApps(); err == nil {
				log.Info("initial inventory ok", "apps", len(apps))
			}
		}()
	}

	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdown)
	log.Info("stopped")
}
