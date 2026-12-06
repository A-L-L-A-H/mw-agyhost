package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
	"github.com/A-L-L-A-H/mw-agyhost/internal/chat"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/daemon"
	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
	"github.com/A-L-L-A-H/mw-agyhost/internal/tray"
	"github.com/A-L-L-A-H/mw-agyhost/internal/webhost"
)

type productionHost struct {
	daemon *daemon.Server
	web    *webhost.Server
	radar  *discovery.Radar
}

func newProductionHost(cfg config.Config, dataDir string) (*productionHost, error) {
	if dataDir == "" {
		dataDir = cfg.Host.DataDir
	}
	if dataDir == "" {
		return nil, errors.New("daemon state unavailable: missing data directory")
	}
	info, err := os.Stat(dataDir)
	if err != nil {
		return nil, fmt.Errorf("daemon state unavailable: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("daemon state unavailable: data directory is not a directory")
	}

	if !daemonStatePresent(dataDir) {
		return nil, errors.New("daemon state unavailable: no persisted kill-switch state")
	}

	d := daemon.NewServer(cfg, dataDir)
	if d == nil {
		return nil, errors.New("daemon state unavailable: daemon not initialized")
	}

	radar := d.Radar()
	if radar == nil {
		return nil, errors.New("daemon state unavailable: discovery state missing")
	}
	_ = radar.Load()
	radar.ScanOnce()

	ui := webhost.New(chat.NewClient(), radar, taskos.NewClient(""), d.Approvals(), dataDir, d)
	return &productionHost{daemon: d, web: ui, radar: radar}, nil
}

func daemonStatePresent(dataDir string) bool {
	paths := []string{
		filepath.Join(dataDir, "state", "kill-switch.json"),
		filepath.Join(dataDir, "kill-switch.json"),
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	if err := config.Migrate(); err != nil {
		fmt.Fprintln(os.Stderr, "config migrate:", err)
		os.Exit(1)
	}
	dataDir, err := config.BaseDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "daemon state:", err)
		os.Exit(1)
	}

	host, err := newProductionHost(cfg, dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := host.daemon.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "daemon:", err)
		os.Exit(1)
	}
	defer func() {
		if err := host.web.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "webhost stop:", err)
		}
		if err := host.daemon.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "daemon stop:", err)
		}
	}()

	if err := host.web.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "webhost:", err)
		os.Exit(1)
	}

	fmt.Println("agy-host", buildinfo.String(), "UI:", host.web.Addr())
	app := tray.New(host.web.Addr(), host.radar)

	trayActions := map[string]func(){
		tray.ActionChat:         func() { app.OpenURL(host.web.Addr() + "/chat") },
		tray.ActionIntegrations: func() { app.OpenURL(host.web.Addr() + "/integrations") },
		tray.ActionApprovals:    func() { app.OpenURL(host.web.Addr() + "/approvals") },
		tray.ActionReport:       func() { app.OpenURL(host.web.Addr() + "/report") },
		tray.ActionSettings:     func() { app.OpenURL(host.web.Addr() + "/settings") },
		tray.ActionDoctor:       func() { app.OpenURL(host.web.Addr() + "/settings") },
		tray.ActionQuit:         cancel,
	}
	for _, action := range app.Menu().Actions() {
		if fn := trayActions[action]; fn != nil {
			app.SetAction(action, fn)
		}
	}

	if err := app.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "tray:", err)
		os.Exit(1)
	}
}
